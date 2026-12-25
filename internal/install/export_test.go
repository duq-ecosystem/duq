package install

// Unattended is the question a deployment asks the installation before it replaces anything, for the tests of the
// package: a deployment itself has no test.
var Unattended = unattended

// ReplaceCore is the step of a deployment that replaces the program of the installation, for the tests of the package.
var ReplaceCore = replaceCore
