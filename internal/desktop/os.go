package desktop

import "runtime"

const isWindows = runtime.GOOS == "windows"

// isPhone: the Android app (phone.go), which shows servers and runs none.
const isPhone = runtime.GOOS == "android"
