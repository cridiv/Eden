package pgcapture

import (
	"testing"

	"github.com/cridiv/Eden/shared"
)

func TestParseTestDecodingInsertAndBuildRowChange(t *testing.T) {
	op, err := ParseTestDecodingLine("table public.orders: INSERT: id[integer]:1 status[text]:'pending' total[integer]:100")
	if err != nil {
		t.Fatal(err)
	}
	if op == nil || op.Table != "orders" || op.Op != shared.RowOpInsert {
		t.Fatalf("decoded operation = %+v, want insert on orders", op)
	}
	row, ok, err := BuildRowChange(op, []string{"id"})
	if err != nil {
		t.Fatal(err)
	}
	if !ok || row.Table != "orders" || row.PK["id"] != int64(1) || row.After["status"] != "pending" {
		t.Fatalf("row = %+v, ok=%t; want primary key 1 and pending status", row, ok)
	}
}

func TestParseTestDecodingUpdateUsesBeforeAndAfter(t *testing.T) {
	op, err := ParseTestDecodingLine("table public.orders: UPDATE: old-key: id[integer]:1 status[text]:'pending' new-tuple: id[integer]:1 status[text]:'paid'")
	if err != nil {
		t.Fatal(err)
	}
	if op == nil || op.Op != shared.RowOpUpdate {
		t.Fatalf("decoded operation = %+v, want update", op)
	}
	row, ok, err := BuildRowChange(op, []string{"id"})
	if err != nil {
		t.Fatal(err)
	}
	if !ok || row.Before["status"] != "pending" || row.After["status"] != "paid" {
		t.Fatalf("row = %+v, ok=%t; want pending -> paid", row, ok)
	}
}

func TestParseLSNAndCompare(t *testing.T) {
	got, err := ParseLSN("0/16B3748")
	if err != nil {
		t.Fatal(err)
	}
	want := uint64(0x16B3748)
	if got != want {
		t.Fatalf("ParseLSN = %#x, want %#x", got, want)
	}
	cmp, err := CompareLSN("0/16B3748", "0/16B3749")
	if err != nil {
		t.Fatal(err)
	}
	if cmp != -1 {
		t.Fatalf("CompareLSN = %d, want -1", cmp)
	}
}
