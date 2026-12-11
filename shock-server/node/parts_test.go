package node

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/MG-RAST/golib/mgo/bson"
)

// What a resuming client needs: the chunks that arrived, by number, and
// enough to tell an intact chunk from one worth sending again.
func TestLoadPartsProgressReportsReceivedChunks(t *testing.T) {
	node := partsListDir(t)
	list := &partsList{
		Count:  4,
		Length: 2,
		Parts: []partsFile{
			{"chunk-1", "md5-one"},
			{},
			{"chunk-3", "md5-three"},
			{},
		},
	}
	if err := node.writeParts(list); err != nil {
		t.Fatalf("writeParts: %v", err)
	}

	state := node.LoadPartsProgress()
	if state == nil {
		t.Fatal("LoadPartsProgress returned nil for an upload in progress")
	}
	if state.Count != 4 || state.Length != 2 || state.VarLen {
		t.Errorf("header wrong: %+v", state)
	}
	if len(state.Received) != 2 {
		t.Fatalf("received %d chunks, want 2: %+v", len(state.Received), state.Received)
	}
	// One-based, matching the part numbers the client PUT and the filenames
	// in the parts directory.
	if state.Received[0].N != 1 || state.Received[0].Md5 != "md5-one" {
		t.Errorf("first received chunk = %+v", state.Received[0])
	}
	if state.Received[1].N != 3 || state.Received[1].Md5 != "md5-three" {
		t.Errorf("second received chunk = %+v", state.Received[1])
	}
}

func TestLoadPartsProgressIsNilWithoutAPartsUpload(t *testing.T) {
	node := partsListDir(t)
	if state := node.LoadPartsProgress(); state != nil {
		t.Errorf("a node with no parts list reported progress: %+v", state)
	}
}

// A node whose chunks have been merged has had its parts directory removed,
// and must look like any other completed node.
func TestLoadPartsProgressIsNilAfterTheMerge(t *testing.T) {
	node := partsListDir(t)
	if err := node.writeParts(&partsList{Count: 1, Length: 1, Parts: []partsFile{{"chunk-1", "md5"}}}); err != nil {
		t.Fatalf("writeParts: %v", err)
	}
	// What the merge does once the last chunk lands.
	if err := os.RemoveAll(node.Path() + "/parts/"); err != nil {
		t.Fatalf("removing the parts directory: %v", err)
	}
	if state := node.LoadPartsProgress(); state != nil {
		t.Errorf("a merged node still reported progress: %+v", state)
	}
}

// The field is a view of parts.json, not a second copy of it. If it ever
// reaches mongo there are two records of the same thing, free to disagree.
func TestPartsStateIsNotPersisted(t *testing.T) {
	node := &Node{Id: "aabbccdd-0000-0000-0000-000000000000"}
	node.Parts = &PartsState{Count: 2, Length: 1, Received: []PartProgress{{N: 1, Md5: "md5"}}}

	encoded, err := bson.Marshal(node)
	if err != nil {
		t.Fatalf("bson.Marshal: %v", err)
	}
	var decoded bson.M
	if err := bson.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("bson.Unmarshal: %v", err)
	}
	for key := range decoded {
		if key == "parts" {
			t.Fatalf("the parts view was written to mongo: %v", decoded["parts"])
		}
	}
}

// Every node that is not mid-upload must serialize exactly as before.
func TestPartsStateIsOmittedFromJSONWhenAbsent(t *testing.T) {
	encoded, err := json.Marshal(&Node{Id: "aabbccdd-0000-0000-0000-000000000000"})
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	var decoded map[string]interface{}
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	if _, present := decoded["parts"]; present {
		t.Errorf("a node with no parts upload serialized a parts key: %s", encoded)
	}
}
