package a

type T struct{}

// Lint fails when the linter reports anything.
//
// More detail.
// +check
func (T) Lint() {}

// Format fails when a file is unformatted.
// +check
func (T) Format() {}

// Test runs the tests.
// +check
func (T) Test() {} // want `check Test: a check's summary says what makes it fail: Test fails when \.\.\.`

// Images fails when an image this workspace publishes has a known
// vulnerability with a fix.
// +check
func (T) Images() {} // want `check Images: the summary must be one line ending with a period, since Dagger shows only the first line`

// Renders every node.
// +generate
func (T) Render() {} // want `generator Render: the summary must start with the function's name`

// Pins brings every pin up to date.
// Git tags first.
// +generate
// +cache="session"
func (T) Pins() {} // want `generator Pins: the summary must stand alone: follow it with a blank comment line`

// Helper is not a check, so anything goes
// here.
func (T) Helper() {}
