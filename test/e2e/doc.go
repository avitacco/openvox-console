// Package e2e holds the end-to-end test a release has to pass: it runs the
// production compose file on the built images and checks that changed code
// reaches a node without a restart. It needs Docker, and only builds with
// the e2e tag:
//
//	make e2e
package e2e
