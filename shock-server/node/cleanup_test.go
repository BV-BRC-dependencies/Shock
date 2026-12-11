package node

import (
	"encoding/json"
	"io/ioutil"
	"os"
	"path/filepath"
	"testing"

	"github.com/MG-RAST/Shock/shock-server/conf"
)

func stagedFile(t *testing.T, dir string, name string) string {
	path := filepath.Join(dir, name)
	if err := ioutil.WriteFile(path, []byte("staged"), 0644); err != nil {
		t.Fatalf("staging %s: %v", path, err)
	}
	return path
}

// The request handlers defer this over every upload. What it removes is a file
// the client sent that the server then refused or could not use; before it
// existed those accumulated in the temp directory with nothing to find them
// by, since the error return discards the map that holds their paths.
func TestRemoveAllFormFilesRemovesLeftovers(t *testing.T) {
	dir := t.TempDir()
	first := stagedFile(t, dir, "first")
	second := stagedFile(t, dir, "second")

	RemoveAllFormFiles(FormFiles{
		"upload": FormFile{Name: "a", Path: first},
		"2":      FormFile{Name: "b", Path: second},
	})

	for _, path := range []string{first, second} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s survived cleanup (err = %v)", path, err)
		}
	}
}

// Consumed entries are deleted from the map by Update as it moves them into
// the node directory, so an empty map is the normal successful case.
func TestRemoveAllFormFilesOnConsumedRequest(t *testing.T) {
	RemoveAllFormFiles(FormFiles{})
}

func TestRemoveAllFormFilesToleratesMissingAndEmptyPaths(t *testing.T) {
	dir := t.TempDir()
	RemoveAllFormFiles(FormFiles{
		"gone":  FormFile{Name: "a", Path: filepath.Join(dir, "never-created")},
		"empty": FormFile{Name: "b", Path: ""},
	})
}

func partsListDir(t *testing.T) *Node {
	conf.Conf["data-path"] = t.TempDir()
	node := &Node{Id: "aabbccdd-0000-0000-0000-000000000000"}
	if err := os.MkdirAll(node.Path()+"/parts", 0777); err != nil {
		t.Fatalf("creating parts directory: %v", err)
	}
	return node
}

func TestWritePartsIsReadableAndLeavesNoTemporary(t *testing.T) {
	node := partsListDir(t)
	want := &partsList{Count: 3, Length: 1, Parts: []partsFile{{"a", "md5a"}, {}, {}}}

	if err := node.writeParts(want); err != nil {
		t.Fatalf("writeParts: %v", err)
	}
	got, err := node.loadParts()
	if err != nil {
		t.Fatalf("loadParts: %v", err)
	}
	if got.Count != want.Count || len(got.Parts) != len(want.Parts) || got.Parts[0][1] != "md5a" {
		t.Errorf("round trip lost data: %+v", got)
	}
	if _, err := os.Stat(node.partsListPath() + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("the staging file was left behind")
	}
}

// The point of writing a sibling and renaming: this file is the only record of
// which chunks have arrived, and it is rewritten once per chunk. A failed
// write must leave the previous list readable rather than truncating it to
// something that will not parse, which would strand the whole upload.
func TestWritePartsLeavesTheOldListIntactWhenTheWriteFails(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("running as root; directory permissions are not enforced")
	}
	node := partsListDir(t)

	first := &partsList{Count: 2, Length: 1, Parts: []partsFile{{"a", "md5a"}, {}}}
	if err := node.writeParts(first); err != nil {
		t.Fatalf("writeParts: %v", err)
	}
	before, err := ioutil.ReadFile(node.partsListPath())
	if err != nil {
		t.Fatalf("reading the parts list: %v", err)
	}

	partsDir := filepath.Dir(node.partsListPath())
	if err := os.Chmod(partsDir, 0500); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	defer os.Chmod(partsDir, 0700)

	second := &partsList{Count: 2, Length: 2, Parts: []partsFile{{"a", "md5a"}, {"b", "md5b"}}}
	if err := node.writeParts(second); err == nil {
		t.Fatal("writeParts into an unwritable directory reported no error")
	}

	after, err := ioutil.ReadFile(node.partsListPath())
	if err != nil {
		t.Fatalf("the parts list is no longer readable after a failed write: %v", err)
	}
	if string(after) != string(before) {
		t.Errorf("the parts list changed despite the write failing:\nbefore %s\nafter  %s", before, after)
	}
	var parsed partsList
	if err := json.Unmarshal(after, &parsed); err != nil {
		t.Errorf("the parts list no longer parses: %v", err)
	}
}
