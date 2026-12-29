// Package prose reads the messages that a Go module's programs show their user, and the captures that hold them.
//
// A capture is a file that saves what a test saw a program show its user, so that a reviewer can read it. TestRefund
// saves its capture as testdata/shown/TestRefund.txtar, in the directory of its package:
//
//	TestRefund shows each state below. go tool jig test writes this file.
//	-- a refund of an order that does not exist --
//	$ shop refund 42
//	shop: no order 42. Run shop orders to list them.
//
// A test tells jig its capture by the lines of [Report], and jig writes the file, with the path from [CaptureFile] and
// the content from [Capture]. [Reports] takes those lines out of what the tests print. [Captures] lists the captures of
// a module, and [Stale] lists those whose top-level test is gone. [Messages] lists the messages in the code, and which
// of them a capture shows.
//
// Stale does not report the capture of a deleted subtest. Delete that file by hand, since its messages still count as
// shown.
package prose
