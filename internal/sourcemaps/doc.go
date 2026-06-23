// Package sourcemaps stores per-release JS source-map artifacts and resolves
// minified stack frames to original source (file, line, column, function, context)
// during digest. Native (dSYM/PDB) symbolication is intentionally out of scope.
package sourcemaps
