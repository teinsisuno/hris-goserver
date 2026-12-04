package org

import "testing"

func TestDepartmentPathFor(t *testing.T) {
	path, level := departmentPathFor("", 1)
	if path != "/1" || level != 1 {
		t.Fatalf("root = (%q, %d), want (/1, 1)", path, level)
	}
	path, level = departmentPathFor("/1", 2)
	if path != "/1/2" || level != 2 {
		t.Fatalf("child = (%q, %d), want (/1/2, 2)", path, level)
	}
	path, level = departmentPathFor("/1/2/", 3)
	if path != "/1/2/3" || level != 3 {
		t.Fatalf("grandchild = (%q, %d), want (/1/2/3, 3)", path, level)
	}
}

func TestCycleInParentChain(t *testing.T) {
	parents := map[int64]int64{2: 1, 3: 2, 4: 3}
	if !cycleInParentChain(2, 4, parents) {
		t.Fatal("memindahkan 2 di bawah 4 harus terdeteksi siklus")
	}
	if cycleInParentChain(2, 1, parents) {
		t.Fatal("parent 1 bukan turunan 2")
	}
	if !cycleInParentChain(2, 2, parents) {
		t.Fatal("diri sendiri harus terdeteksi")
	}
}

func TestWorkBaseMapOmitsBranchID(t *testing.T) {
	m := workBaseRow{ID: 1, Code: "BASE-01", Name: "Pusat"}.mapValue()
	if _, ok := m["branch_id"]; ok {
		t.Fatal("branch_id tidak boleh diekspos lagi")
	}
}
