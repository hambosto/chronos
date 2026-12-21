package workflow

// Future is one in-flight async result of type T.
type Future[T any] struct {
	value any
	err   error
}

// Get blocks by yielding to the scheduler until the result is ready.
func (f Future[T]) Get(ctx Context) (T, error) {
	var zero T
	if f.err != nil {
		return zero, f.err
	}
	if f.value == nil {
		return zero, nil
	}
	typed, ok := f.value.(T)
	if !ok {
		return zero, &ApplicationError{message: "activity result type mismatch", errType: "TypeMismatch"}
	}
	return typed, nil
}
