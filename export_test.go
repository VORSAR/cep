package cep

// AppListOf is the engine's app list, for the facade's test that walks everything a runtime holds (package cep_test):
// the list sits behind an atomic pointer, which reflection reads only by unsafe means, so the walk reads it here.
func AppListOf(r *Runtime) any { return r.rt.AppListForTest() }
