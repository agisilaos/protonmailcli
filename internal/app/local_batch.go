package app

// A local batch saves state once. Previews and replayed rows count toward
// the result without marking state dirty.
func runLocalBatch(count int, process func(int) (batchItemResponse, bool, error)) (any, bool, error) {
	resp := newBatchResult("local", count)
	changed := false
	for i := range count {
		result, modified, err := process(i)
		if err != nil {
			return nil, false, err
		}
		resp.add(result)
		changed = changed || modified
	}
	resp.finish(1)
	return resp, changed, nil
}
