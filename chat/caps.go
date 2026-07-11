package chat

// AsCatalog returns p as ModelCatalog when supported.
func AsCatalog(p Provider) (ModelCatalog, bool) {
	c, ok := p.(ModelCatalog)
	return c, ok
}

// AsInspector returns p as ModelInspector when supported.
func AsInspector(p Provider) (ModelInspector, bool) {
	c, ok := p.(ModelInspector)
	return c, ok
}

// AsRunning returns p as RunningModels when supported.
func AsRunning(p Provider) (RunningModels, bool) {
	c, ok := p.(RunningModels)
	return c, ok
}

// AsFactory returns p as ModelFactory when supported.
func AsFactory(p Provider) (ModelFactory, bool) {
	c, ok := p.(ModelFactory)
	return c, ok
}
