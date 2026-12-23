package diff

import "regexp"

var (
	generatedNames = regexp.MustCompile(`(?i)(^|/)(package-lock\.json|npm-shrinkwrap\.json|yarn\.lock|pnpm-lock\.yaml|bun\.lockb?|go\.sum|cargo\.lock|poetry\.lock|uv\.lock|pipfile\.lock|composer\.lock|gemfile\.lock|podfile\.lock|flake\.lock|packages\.lock\.json|gradle\.lockfile|pubspec\.lock|mix\.lock)$`)
	generatedPaths = regexp.MustCompile(`(?i)(^|/)(vendor|node_modules|third_party|__snapshots__|dist|\.yarn)/|\.(min\.(js|css)|snap|map|pb\.go|pb\.gw\.go|pb\.cc|pb\.h|g\.dart|freezed\.dart|designer\.cs)$|_pb2(_grpc)?\.pyi?$|\.generated\.|\.gen\.[a-z]+$|zz_generated|_generated\.[a-z]+$`)
)

// IsGenerated tells from the path whether a tool wrote the file, such as a lock file.
func IsGenerated(p string) bool {
	return generatedNames.MatchString(p) || generatedPaths.MatchString(p)
}
