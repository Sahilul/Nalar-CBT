package server

// pageOffset menghitung offset paginasi sebagai int32 dengan batas aman.
func pageOffset(page, perPage int) int32 {
	if page < 1 {
		page = 1
	}
	off := (page - 1) * perPage
	if off < 0 || off > 1<<30 {
		return 0
	}
	return int32(off)
}
