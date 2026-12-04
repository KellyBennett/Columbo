package columbo

func (a *engine) takesPart(f *file, smell string) bool {
	return f.included
}
