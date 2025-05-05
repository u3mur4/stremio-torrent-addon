package torrent

import (
	"sort"
)

// Define a generic struct to hold an item and its associated point value
type Pair[T any] struct {
	Item  T
	Point int
}

// PointBasedSorter is a generic struct that sorts items based on point values
type PointBasedSorter[T any] struct {
	Pairs []Pair[T]
}

// NewPointBasedSorter creates a new PointBasedSorter instance
func NewPointBasedSorter[T any]() *PointBasedSorter[T] {
	return &PointBasedSorter[T]{Pairs: []Pair[T]{}}
}

// Append adds a new item and its associated point value to the PointBasedSorter
func (s *PointBasedSorter[T]) Append(item T, point int) {
	s.Pairs = append(s.Pairs, Pair[T]{Item: item, Point: point})
}

// Sort sorts the pairs by their point value and returns the sorted slice of items
func (s *PointBasedSorter[T]) Sort() []T {
	sort.SliceStable(s.Pairs, func(i, j int) bool {
		return s.Pairs[i].Point > s.Pairs[j].Point
	})

	var sortedItems []T
	for _, pair := range s.Pairs {
		sortedItems = append(sortedItems, pair.Item)
	}

	return sortedItems
}
