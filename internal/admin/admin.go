// Package admin runs a program with administrator rights, after the operating
// system has asked the user.
package admin

import "errors"

// ErrDenied means that the user did not give the permission.
var ErrDenied = errors.New("administrator permission denied")
