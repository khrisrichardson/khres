// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

// once is a value read once, on its first use: a read that fails is tried
// again on the next. Its zero value is ready to use.
type once[T any] struct {
	read  bool
	value T
}

// get returns the value, reading it with read the first time.
func (o *once[T]) get(read func() (T, error)) (T, error) {
	if o.read {
		return o.value, nil
	}

	value, err := read()
	if err != nil {
		return value, err
	}

	o.read, o.value = true, value

	return value, nil
}

// onceBy is a value read once for each key, as once is. Its zero value is
// ready to use.
type onceBy[K comparable, T any] struct {
	values map[K]T
}

// get returns the value of key, reading it with read the first time.
func (o *onceBy[K, T]) get(key K, read func() (T, error)) (T, error) {
	if value, ok := o.values[key]; ok {
		return value, nil
	}

	value, err := read()
	if err != nil {
		return value, err
	}

	if o.values == nil {
		o.values = map[K]T{}
	}

	o.values[key] = value

	return value, nil
}
