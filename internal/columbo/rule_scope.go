package columbo

import (
	"slices"
	"strings"
)

var compositionRootSmells = map[string]bool{commentSmell: true, duplicateSmell: true, forwardingSmell: true, literalLayoutSmell: true, swappableSmell: true}

func (a *engine) takesPart(f *file, smell string) bool {
	return f.included && (compositionRootSmells[smell] || !f.compositionRoot())
}

func (f *file) compositionRoot() bool {
	return f.pkg.Name == "main" || slices.Contains(strings.Split(f.packagePath(), "/"), "cmd")
}
