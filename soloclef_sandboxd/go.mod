// The stack's sandbox service: it holds the Docker socket and nothing else,
// gives each chat thread a locked-down container of its own from the stack's
// sandbox image, runs commands in it through `docker exec`, moves files in
// and out the same way, and removes it when it has been idle too long. It
// keeps one started, unused spare of the image, so a new thread does not
// wait for a container to be made and the image is never without a
// container. The API and the worker reach it over HTTP with a key
// (soloclef_studio/sandbox is their client).
//
// A module of its own, with no requirements: the Engine API calls it makes
// are a handful of JSON requests on a Unix socket, which the standard library
// does in a page (docker/), where Docker's own SDK would bring dozens of
// modules for the same few calls.
module git.danvics.com/danvics/soloclef/soloclef_sandboxd

go 1.25.0
