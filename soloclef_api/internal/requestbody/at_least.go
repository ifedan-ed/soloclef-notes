package requestbody

import "strconv"

// AtLeast words the refusal for a number below its minimum.
func AtLeast(minimum int64) string {
	return "Input should be greater than or equal to " + strconv.FormatInt(minimum, 10)
}
