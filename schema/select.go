package schema

const maxSelectNum = 5

func receiveN[T any](
	indexes []int,
	ss []*stream[T],
) (int, *streamItem[T], bool) {
	switch len(indexes) {
	case 1:
		item, ok := <-ss[indexes[0]].items
		return indexes[0], &item, ok

	case 2:
		select {
		case item, ok := <-ss[indexes[0]].items:
			return indexes[0], &item, ok
		case item, ok := <-ss[indexes[1]].items:
			return indexes[1], &item, ok
		}

	case 3:
		select {
		case item, ok := <-ss[indexes[0]].items:
			return indexes[0], &item, ok
		case item, ok := <-ss[indexes[1]].items:
			return indexes[1], &item, ok
		case item, ok := <-ss[indexes[2]].items:
			return indexes[2], &item, ok
		}

	case 4:
		select {
		case item, ok := <-ss[indexes[0]].items:
			return indexes[0], &item, ok
		case item, ok := <-ss[indexes[1]].items:
			return indexes[1], &item, ok
		case item, ok := <-ss[indexes[2]].items:
			return indexes[2], &item, ok
		case item, ok := <-ss[indexes[3]].items:
			return indexes[3], &item, ok
		}

	case 5:
		select {
		case item, ok := <-ss[indexes[0]].items:
			return indexes[0], &item, ok
		case item, ok := <-ss[indexes[1]].items:
			return indexes[1], &item, ok
		case item, ok := <-ss[indexes[2]].items:
			return indexes[2], &item, ok
		case item, ok := <-ss[indexes[3]].items:
			return indexes[3], &item, ok
		case item, ok := <-ss[indexes[4]].items:
			return indexes[4], &item, ok
		}

	default:
		panic("invalid active source count")
	}
}
