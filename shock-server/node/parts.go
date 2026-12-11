package node

import (
	"crypto/md5"
	"encoding/json"
	"errors"
	"fmt"
	e "github.com/MG-RAST/Shock/shock-server/errors"
	"github.com/MG-RAST/Shock/shock-server/util"
	"github.com/MG-RAST/golib/mgo/bson"
	"io"
	"io/ioutil"
	"os"
	"strconv"
)

type partsFile []string

type partsList struct {
	Count  int         `json:"count"`
	Length int         `json:"length"`
	VarLen bool        `json:"varlen"`
	Parts  []partsFile `json:"parts"`
}

// Parts functions
func (node *Node) loadParts() (p *partsList, err error) {
	pf, err := ioutil.ReadFile(node.partsListPath())
	if err != nil {
		return
	}
	p = &partsList{}
	err = json.Unmarshal(pf, &p)
	if err != nil {
		return
	}
	return
}

func (node *Node) writeParts(p *partsList) (err error) {
	pm, err := json.Marshal(p)
	if err != nil {
		return
	}
	// Write to a sibling and rename, rather than truncating in place. This
	// file is rewritten once per chunk and is the only record of which parts
	// have arrived: a crash or a full disk during a truncating write leaves a
	// short JSON document, and the whole multi-part upload is then
	// unrecoverable. Failing the write of the temporary file instead leaves
	// the previous list intact. The temporary is in the same directory, so
	// the rename is atomic.
	path := node.partsListPath()
	tmpPath := path + ".tmp"
	if err = ioutil.WriteFile(tmpPath, pm, 0644); err != nil {
		return
	}
	if err = os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return
	}
	return
}

func (node *Node) partsCount() int {
	p, err := node.loadParts()
	if err != nil {
		return -1
	}
	return p.Count
}

func (node *Node) isVarLen() bool {
	p, err := node.loadParts()
	if err != nil {
		return false
	}
	return p.VarLen
}

func (node *Node) initParts(partsCount string) (err error) {
	// Function should only be called with a postive integer or string 'unknown'
	count, cerr := strconv.Atoi(partsCount)
	if partsCount != "unknown" && cerr != nil {
		return cerr
	}
	p := &partsList{}
	err = os.MkdirAll(fmt.Sprintf("%s/parts", node.Path()), 0777)
	if partsCount == "unknown" {
		p = &partsList{Count: 0, Length: 0, VarLen: true, Parts: make([]partsFile, 0)}
	} else {
		p = &partsList{Count: count, Length: 0, VarLen: false, Parts: make([]partsFile, count)}
	}
	err = node.writeParts(p)
	return
}

func (node *Node) addVirtualParts(ids []string) (err error) {
	nodes := Nodes{}
	if _, err := dbFind(bson.M{"id": bson.M{"$in": ids}}, &nodes, nil); err != nil {
		return err
	}
	if len(ids) != len(nodes) {
		return errors.New("unable to load all node ids.")
	}
	node.File.Virtual = true
	for _, n := range nodes {
		if n.HasFile() {
			node.File.VirtualParts = append(node.File.VirtualParts, n.Id)
		} else {
			return errors.New("node %s: has no file. All nodes in source must have files.")
		}
	}
	if reader, err := node.FileReader(); err == nil {
		defer reader.Close()
		md5h := md5.New()
		n, err := io.Copy(md5h, reader)
		if err != nil {
			return err
		}
		node.File.Checksum["md5"] = fmt.Sprintf("%x", md5h.Sum(nil))
		node.File.Size = n
	} else {
		return err
	}
	err = node.Save()
	return
}

func (node *Node) addPart(n int, file *FormFile) (err error) {
	// load
	p, err := node.loadParts()
	if err != nil {
		return err
	}

	if n >= p.Count && !p.VarLen {
		return errors.New("part number is greater than node length: " + strconv.Itoa(p.Length))
	}

	if n < p.Count && len(p.Parts[n]) > 0 {
		return errors.New(e.FileImut)
	}

	// create part
	part := partsFile{file.Name, file.Checksum["md5"]}

	// add part to node
	if p.VarLen == true && n >= p.Count {
		for i := p.Count; i < n; i = i + 1 {
			p.Parts = append(p.Parts, partsFile{})
			p.Count = p.Count + 1
		}
		p.Parts = append(p.Parts, part)
		p.Count = p.Count + 1
		p.Length = p.Length + 1
	} else {
		p.Parts[n] = part
		p.Length = p.Length + 1
	}

	// put part into data directory
	if err = util.MoveFile(file.Path, fmt.Sprintf("%s/parts/%d", node.Path(), n+1)); err != nil {
		return err
	}

	// rewrite
	if err = node.writeParts(p); err != nil {
		return err
	}

	// create file if done with non-variable length node
	if !p.VarLen && p.Length == p.Count {
		if err = node.SetFileFromParts(p, false); err != nil {
			return err
		}
		if err = os.RemoveAll(node.Path() + "/parts/"); err != nil {
			return err
		}
	}
	return
}

func (node *Node) closeVarLenPartial() (err error) {
	p, err := node.loadParts()
	if err != nil {
		return err
	}

	// Second param says we will allow empty parts in merging of those parts
	if err = node.SetFileFromParts(p, true); err != nil {
		return err
	}
	if err = os.RemoveAll(node.Path() + "/parts/"); err != nil {
		return err
	}
	return
}

func (node *Node) partsListPath() string {
	return node.Path() + "/parts/parts.json"
}

// PartProgress identifies one chunk of a parts upload that has arrived. The
// md5 is of that chunk alone, so a client resuming an upload can tell a chunk
// that landed intact from one it should send again.
type PartProgress struct {
	N   int    `json:"n"`
	Md5 string `json:"md5,omitempty"`
}

// PartsState is the read-only view of a parts upload's progress. It is served
// with the node and never stored; parts.json in the node directory remains the
// only copy.
type PartsState struct {
	Count    int            `json:"count"`
	Length   int            `json:"length"`
	VarLen   bool           `json:"varlen"`
	Received []PartProgress `json:"received"`
}

// LoadPartsProgress reports which chunks of a parts upload have arrived.
//
// Without this a client that lost its connection part way through a large
// chunked upload has no way to ask: the only probe available is to send a
// chunk and see whether it is rejected as immutable, which costs as much as
// uploading it. nil means there is nothing to report -- an ordinary node, or
// one whose parts have already been merged into the data file and removed.
func (node *Node) LoadPartsProgress() *PartsState {
	p, err := node.loadParts()
	if err != nil {
		return nil
	}
	state := &PartsState{
		Count:    p.Count,
		Length:   p.Length,
		VarLen:   p.VarLen,
		Received: []PartProgress{},
	}
	for i, part := range p.Parts {
		if len(part) == 0 {
			continue
		}
		progress := PartProgress{N: i + 1}
		if len(part) > 1 {
			progress.Md5 = part[1]
		}
		state.Received = append(state.Received, progress)
	}
	return state
}
