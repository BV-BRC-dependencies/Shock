package util

import (
	"github.com/MG-RAST/Shock/shock-server/conf"
	"github.com/MG-RAST/golib/stretchr/goweb/context"
	"io"
	"math/rand"
	"os"
	"strconv"
	"syscall"
	"time"
)

const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz1234567890"

// Arrays to check for valid param and file form names for node creation and updating, and also acl modification.
// Note: indexing and querying do not use functions that use these arrays and thus we don't have to include those field names.
var validParams = []string{"action", "all", "attributes_str", "copy_data", "copy_indexes", "delete", "file_name", "format", "ids", "index_name", "linkage", "operation", "owner", "parent_index", "parent_node", "parts", "path", "read", "source", "tags", "type", "users", "write"}
var validFiles = []string{"attributes", "subset_indices", "upload"}

type UrlResponse struct {
	Url       string `json:"url"`
	ValidTill string `json:"validtill"`
}

type Query struct {
	list map[string][]string
}

func Q(l map[string][]string) *Query {
	return &Query{list: l}
}

func (q *Query) Has(key string) bool {
	if _, has := q.list[key]; has {
		return true
	}
	return false
}

func (q *Query) Value(key string) string {
	return q.list[key][0]
}

func (q *Query) List(key string) []string {
	return q.list[key]
}

func (q *Query) All() map[string][]string {
	return q.list
}

func RandString(l int) (s string) {
	rand.Seed(time.Now().UTC().UnixNano())
	c := make([]byte, l)
	for i := 0; i < l; i++ {
		c[i] = chars[rand.Intn(len(chars))]
	}
	return string(c)
}

func ToInt(s string) (i int) {
	i, _ = strconv.Atoi(s)
	return
}

func ApiUrl(ctx context.Context) string {
	if conf.Conf["api-url"] != "" {
		return conf.Conf["api-url"]
	}
	return "http://" + ctx.HttpRequest().Host
}

func StringInSlice(a string, list []string) bool {
	for _, b := range list {
		if b == a {
			return true
		}
	}
	return false
}

func IsValidParamName(a string) bool {
	for _, b := range validParams {
		if b == a {
			return true
		}
	}
	return false
}

func IsValidFileName(a string) bool {
	for _, b := range validFiles {
		if b == a {
			return true
		}
	}
	return false
}

// MoveFile moves src to dst, falling back to copy-and-delete when the two are
// on different filesystems.
//
// os.Rename fails with EXDEV across a filesystem boundary, which is exactly
// what happens once the temp directory is configured onto a different device
// than the data directory. Every caller here is moving a finished file into
// the data tree, so the copy is written beside the destination and renamed
// into place: a crash mid-copy leaves a stray .part file rather than a
// truncated node data file or index.
func MoveFile(src string, dst string) error {
	err := os.Rename(src, dst)
	if err == nil {
		return nil
	}
	linkErr, ok := err.(*os.LinkError)
	if !ok || linkErr.Err != syscall.EXDEV {
		return err
	}

	partial := dst + ".part"
	if _, err := CopyFile(src, partial); err != nil {
		os.Remove(partial)
		return err
	}
	if err := os.Rename(partial, dst); err != nil {
		os.Remove(partial)
		return err
	}
	return os.Remove(src)
}

func CopyFile(src string, dst string) (int64, error) {
	sf, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer sf.Close()
	df, err := os.Create(dst)
	if err != nil {
		return 0, err
	}
	defer df.Close()
	return io.Copy(df, sf)
}
