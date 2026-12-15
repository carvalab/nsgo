package core

import "testing"

// indexedList mounts a Keyed list of 800px height and 40px rows, scrolled to
// row start (rows start..start+19 are live), and counts Key calls and reads
// past the list.
func indexedList(t *testing.T, initial []int, start int) (h *host, rows *Signal[[]int], calls, past *int, list *listNode) {
	t.Helper()
	n, oob := 0, 0
	h = newHost(t, Size{Width: 200, Height: 800}, func(cx *Scope) Node {
		rows = NewSignalFunc(cx, initial, nil)
		return List{TestID: "list", Count: func() int { return len(rows.Get()) },
			InitialScrollIndex: start,
			Key: func(i int) any {
				n++
				all := rows.Get()
				if i < 0 || i >= len(all) {
					oob++
					return -1
				}
				return all[i]
			},
			Style: Style{FlexGrow: 1}, EstimatedSize: 40,
			Row: func(cx *Scope, row ListRow) Node {
				return Text{Style: Style{Height: Pt(40)}, ContentFunc: func() string { return "row" }}
			}}
	})
	h.commit()
	h.paced()
	list = h.find("list").ownExtra().list
	if list == nil {
		t.Fatal("no list node")
	}
	return h, rows, &n, &oob, list
}

func keysFrom(start, n int) []int {
	all := make([]int, n)
	for i := range all {
		all[i] = start + i
	}
	return all
}

func (h *host) setIndexed(rows *Signal[[]int], next []int) {
	rows.Set(next)
	h.commit()
	h.paced()
}

// A mount of more than 4,096 rows reads row 0's key once (the tracked
// probe) and each live cell's key, never every row's.
func TestIndexedKeysMountReadsOnlyLiveCells(t *testing.T) {
	_, _, calls, past, list := indexedList(t, keysFrom(0, 10000), 0)
	if *past != 0 {
		t.Fatalf("mount read %d keys past the list", *past)
	}
	live := len(list.byIndex)
	if live == 0 {
		t.Fatal("no live cells at mount")
	}
	if got := *calls; got > live+2 {
		t.Fatalf("mount read %d keys for %d live cells of 10,000 rows", got, live)
	}
	if list.st.count != 10000 {
		t.Fatalf("count %d", list.st.count)
	}
}

// An append reads the live cells' keys only; a prepend moves the live
// cells down and leaves their cells with the same rows.
func TestIndexedKeysAppendAndPrependAtTop(t *testing.T) {
	h, rows, calls, _, list := indexedList(t, keysFrom(0, 10000), 0)
	live := len(list.byIndex)
	*calls = 0
	h.setIndexed(rows, append(keysFrom(0, 10000), 10000, 10001))
	if n := *calls; n > 2*live+2 {
		t.Fatalf("append read %d keys for %d live cells", n, live)
	}
	cell := list.byIndex[0]
	*calls = 0
	next := append([]int{-5, -4, -3, -2, -1}, keysFrom(0, 10002)...)
	h.setIndexed(rows, next)
	if n := *calls; n > 2*live+10 {
		t.Fatalf("prepend at 0 read %d keys for %d live cells", n, live)
	}
	if list.byIndex[5] != cell {
		t.Fatal("row 0's cell did not shift to row 5")
	}
	if n := list.st.sizes[5]; isNaN(n) || n != 40 {
		t.Fatalf("row 5's size %v, want 40", n)
	}
}

// A prepend above a scrolled viewport that starts past row 0 pairs only
// the live rows (fast path 2 without live[0] at 0): rows the list did not
// have live are unmeasured, not shifted.
func TestIndexedKeysPrependAboveScrolledViewport(t *testing.T) {
	h, rows, _, past, list := indexedList(t, keysFrom(0, 10000), 100)
	// Measure rows 0..19 by scrolling to the top and back.
	list.st.offset = 0
	h.commit()
	h.paced()
	if list.byIndex[0] == nil {
		t.Fatal("rows 0.. are not live at the top")
	}
	before100 := list.st.sizes[100]
	// Scroll back to row 100.
	list.st.offset = 100 * 40
	h.commit()
	h.paced()
	if list.byIndex[100] == nil {
		t.Fatal("row 100 is not live again")
	}
	// Insert 5 rows at index 50: above the live rows, below row 0.
	next := append(append(keysFrom(0, 50), -5, -4, -3, -2, -1), keysFrom(50, 9950)...)
	h.setIndexed(rows, next)
	if *past != 0 {
		t.Fatalf("read %d keys past the list", *past)
	}
	if list.byIndex[105] == nil || list.byIndex[105].key != 100 {
		t.Fatalf("row 100 is not at 105: %v", list.byIndex[105])
	}
	if got := list.st.sizes[105]; got != before100 {
		t.Fatalf("row 100's size moved to 105 as %v, want %v", got, before100)
	}
	if !isNaN(list.st.sizes[5]) {
		t.Fatalf("row 5 kept a size %v: an unpaired row is unmeasured", list.st.sizes[5])
	}
}

func TestIndexedKeysDeleteAboveScrolledViewport(t *testing.T) {
	h, rows, _, _, list := indexedList(t, keysFrom(0, 10000), 100)
	cell := list.byIndex[100]
	next := append(keysFrom(0, 50), keysFrom(55, 9945)...)
	h.setIndexed(rows, next)
	if list.byIndex[95] != cell {
		t.Fatal("row 100's cell did not shift to row 95")
	}
	if list.st.count != 9995 {
		t.Fatalf("count %d", list.st.count)
	}
}

// Stale cell keys: after an update refreshes a cell that did not move
// (swapping row 100 and row 500), a later swap pairs by the new keys, not
// the key the cell kept from the first update.
func TestIndexedKeysRefreshEverySurvivingCell(t *testing.T) {
	h, rows, _, _, list := indexedList(t, keysFrom(0, 10000), 100)
	cell100, cell105 := list.byIndex[100], list.byIndex[105]
	next := keysFrom(0, 10000)
	next[100], next[500] = next[500], next[100]
	h.setIndexed(rows, next)
	if list.byIndex[100] != cell100 || cell100.key != 500 {
		t.Fatalf("cell 100 kept key %v, want 500 (stale key)", cell100.key)
	}
	// Swap rows 105 and 500: row 500 now holds key 100, row 105 key 105.
	next[105], next[500] = next[500], next[105]
	h.setIndexed(rows, next)
	if list.byIndex[105] != cell105 {
		t.Fatal("cell 105 moved: a stale key paired it")
	}
	if cell105.key != 100 {
		t.Fatalf("cell 105's key %v, want 100", cell105.key)
	}
}

// A pair can take a cell to a new index past the end of the shorter list:
// the diff pairs rows, lets go cells past the count, and never reads a key
// past the list.
func TestIndexedKeysPairPastTheShorterList(t *testing.T) {
	h, rows, _, past, list := indexedList(t, keysFrom(0, 10000), 9500)
	if list.byIndex[9500] == nil {
		t.Fatalf("row 9500 is not live: %d cells", len(list.byIndex))
	}
	cell9500, cell9501 := list.byIndex[9500], list.byIndex[9501]
	next := make([]int, 9000)
	for i := range next {
		next[i] = 100000 + i
	}
	for i := range 19 {
		next[i] = 9501 + i
	}
	next[8500] = 9500
	h.setIndexed(rows, next)
	if *past != 0 {
		t.Fatalf("read %d keys past the list", *past)
	}
	if list.st.count != 9000 {
		t.Fatalf("count %d, want 9000", list.st.count)
	}
	if list.byIndex[8500] != cell9500 {
		t.Fatal("row 9500's cell did not move to 8500")
	}
	for i := range list.byIndex {
		if i >= 9000 {
			t.Fatalf("a cell stayed at %d, past the count", i)
		}
	}
	if cell9501.hasKey && cell9501.key == 9501 {
		t.Fatal("cell 9501 kept its stale key")
	}
}

// A fixed Count does not change, so the guard stays subscribed through row
// 0's tracked key: a reorder still re-diffs the live cells.
func TestIndexedKeysFixedCountReDiffs(t *testing.T) {
	var rotate *Signal[bool]
	keyCalls := 0
	h := newHost(t, Size{Width: 200, Height: 800}, func(cx *Scope) Node {
		rotate = NewSignal(cx, false)
		base := keysFrom(0, 10000)
		return List{TestID: "list",
			Count: func() int { return len(base) },
			Key: func(i int) any {
				keyCalls++
				if rotate.Get() {
					return base[(i+1)%len(base)]
				}
				return base[i]
			},
			Style: Style{FlexGrow: 1}, EstimatedSize: 40,
			Row: func(cx *Scope, row ListRow) Node {
				return Text{Style: Style{Height: Pt(40)}, ContentFunc: func() string { return "row" }}
			}}
	})
	h.commit()
	h.paced()
	ln := h.find("list").ownExtra().list
	cell1 := ln.byIndex[1]
	keyCalls = 0
	rotate.Set(true)
	h.commit()
	h.paced()
	if keyCalls == 0 {
		t.Fatal("a fixed-Count list did not re-diff when its order changed")
	}
	if ln.byIndex[0] != cell1 {
		t.Fatal("row 1's cell did not move to row 0")
	}
}

// Crossing 4,096 rows each way keeps the cells' keys current: a swap after
// the crossing pairs the cells by their new rows.
func TestIndexedKeysCrossingTheFullLimit(t *testing.T) {
	h, rows, _, past, list := indexedList(t, keysFrom(0, 4090), 0)
	h.setIndexed(rows, keysFrom(0, 4100))
	h.setIndexed(rows, keysFrom(0, 4090))
	if list.byIndex[0] == nil {
		t.Fatal("no live cells after crossing down")
	}
	// Swap rows 3 and 5: their cells swap.
	cell3, cell5 := list.byIndex[3], list.byIndex[5]
	next := keysFrom(0, 4090)
	next[3], next[5] = next[5], next[3]
	h.setIndexed(rows, next)
	if list.byIndex[5] != cell3 || list.byIndex[3] != cell5 {
		t.Fatal("the swap after crossing 4,096 did not pair the cells")
	}
	// Up past the limit, down under it, and up again.
	h.setIndexed(rows, keysFrom(0, 4100))
	h.setIndexed(rows, keysFrom(0, 4000))
	if !isNaN(list.st.sizes[0]) && list.st.count != 4000 {
		t.Fatalf("count %d after crossing under the limit", list.st.count)
	}
	h.setIndexed(rows, keysFrom(0, 4100))
	if *past != 0 {
		t.Fatalf("read %d keys past the list", *past)
	}
	if list.st.count != 4100 {
		t.Fatalf("count %d, want 4100", list.st.count)
	}
}

// Duplicate keys pair in order: deleting a row among duplicated keys moves
// the live cells after it and lets the cell whose key is gone go.
func TestIndexedKeysDuplicateKeysPairInOrder(t *testing.T) {
	initial := make([]int, 10000)
	for i := range initial {
		initial[i] = i / 2
	}
	h, rows, _, past, list := indexedList(t, initial, 0)
	cell4 := list.byIndex[4]
	next := append(append([]int{}, initial[:3]...), initial[4:]...)
	h.setIndexed(rows, next)
	if *past != 0 {
		t.Fatalf("read %d keys past the list", *past)
	}
	if list.byIndex[3] != cell4 {
		t.Fatal("the cell of key 2 at old row 4 did not take row 3")
	}
	for i, c := range list.byIndex {
		if c.hasKey && c.key != next[i] {
			t.Fatalf("cell at %d has key %v, want %v", i, c.key, next[i])
		}
	}
}

// A reverse of 10,000 rows pairs nothing in its window: the cells stay at
// their rows showing the reversed rows, and take their new rows' keys.
func TestIndexedKeysReverseKeepsCellsAndRefreshesKeys(t *testing.T) {
	h, rows, calls, _, list := indexedList(t, keysFrom(0, 10000), 0)
	cell0 := list.byIndex[0]
	*calls = 0
	rev := keysFrom(0, 10000)
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	h.setIndexed(rows, rev)
	if n := *calls; n >= 1000 {
		t.Fatalf("reversing 10,000 rows read %d keys", n)
	}
	if list.byIndex[0] != cell0 {
		t.Fatal("row 0's cell did not stay")
	}
	if cell0.key != 9999 {
		t.Fatalf("row 0's cell kept key %v, want 9999", cell0.key)
	}
	// A swap at the top after the reverse pairs by the refreshed keys.
	cell3, cell5 := list.byIndex[3], list.byIndex[5]
	rev[3], rev[5] = rev[5], rev[3]
	h.setIndexed(rows, rev)
	if list.byIndex[5] != cell3 || list.byIndex[3] != cell5 {
		t.Fatal("the swap after the reverse paired by stale keys")
	}
}
