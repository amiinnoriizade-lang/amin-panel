package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSnapshotIsDetachedFromLiveState(t *testing.T) {
	s,err:=Open(filepath.Join(t.TempDir(),"state.json"));if err!=nil{t.Fatal(err)}
	now:=time.Now().UTC()
	if err=s.Update(func(st *State)error{
		st.Admin=&Admin{Username:"admin",Salt:"salt",PasswordHash:"hash"}
		st.Nodes=append(st.Nodes,Node{ID:"n1",Name:"node",LastSeen:&now})
		return nil
	});err!=nil{t.Fatal(err)}
	snap:=s.Snapshot()
	snap.Admin.Username="changed"
	snap.Nodes[0].Name="changed"
	*snap.Nodes[0].LastSeen=time.Time{}
	if got:=s.Snapshot();got.Admin.Username!="admin"||got.Nodes[0].Name!="node"||!got.Nodes[0].LastSeen.Equal(now){
		t.Fatalf("snapshot mutation escaped into live state: %#v",got)
	}
}

func TestUpdatePersistsAtomicallyWithPrivatePermissions(t *testing.T) {
	path:=filepath.Join(t.TempDir(),"nested","state.json")
	s,err:=Open(path);if err!=nil{t.Fatal(err)}
	if err=s.Update(func(st *State)error{st.Nodes=append(st.Nodes,Node{ID:"node-1"});return nil});err!=nil{t.Fatal(err)}
	info,err:=os.Stat(path);if err!=nil{t.Fatal(err)}
	if info.Mode().Perm()!=0600{t.Fatalf("state permissions=%o, want 600",info.Mode().Perm())}
	reloaded,err:=Open(path);if err!=nil{t.Fatal(err)}
	if got:=reloaded.Snapshot();len(got.Nodes)!=1||got.Nodes[0].ID!="node-1"{t.Fatalf("reloaded state=%#v",got)}
	entries,err:=os.ReadDir(filepath.Dir(path));if err!=nil{t.Fatal(err)}
	if len(entries)!=1||entries[0].Name()!="state.json"{t.Fatalf("temporary files were left behind: %#v",entries)}
}

func TestFailedUpdateDoesNotChangeLiveState(t *testing.T) {
	s,err:=Open(filepath.Join(t.TempDir(),"state.json"));if err!=nil{t.Fatal(err)}
	want:=os.ErrPermission
	if err=s.Update(func(st *State)error{st.Nodes=append(st.Nodes,Node{ID:"must-not-commit"});return want});err!=want{t.Fatalf("error=%v, want %v",err,want)}
	if got:=s.Snapshot();len(got.Nodes)!=0{t.Fatalf("failed update changed state: %#v",got)}
}
