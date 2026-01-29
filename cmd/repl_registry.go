package cmd

type replCommand struct {
	needsPage bool
}

var replRegistry = map[string]replCommand{
	// interactive navigation
	"elem":   {needsPage: true},
	"body":   {needsPage: true},
	"head":   {needsPage: true},
	"search": {needsPage: true},
	"find":   {needsPage: true},
	"first":  {needsPage: true},
	"last":   {needsPage: true},
	"next":   {needsPage: true},
	"ns":     {needsPage: true},
	"prev":   {needsPage: true},
	"ps":     {needsPage: true},
	"walk":   {needsPage: true},
	"child":  {needsPage: true},
	"parent": {needsPage: true},

	// element interaction
	"click":  {needsPage: true},
	"rclick": {needsPage: true},
	"type":   {needsPage: true},

	// inspection
	"box":            {needsPage: true},
	"text":           {needsPage: true},
	"html":           {needsPage: true},
	"describe":       {needsPage: true},
	"xpath":          {needsPage: true},
	"computed-style": {needsPage: true},

	// a11y helpers
	"quax":     {needsPage: true},
	"pick":     {needsPage: true},
	"markdown": {needsPage: true},

	// ai chat
	"ai":   {needsPage: true},
	"chat": {needsPage: true},

	// session helpers
	"reload": {needsPage: true},
	"set":    {needsPage: false},
	"clear":  {needsPage: false},
	"cls":    {needsPage: false},
	"exit":   {needsPage: false},
	"q":      {needsPage: false},
	"bye":    {needsPage: false},
}

func replNeedsPage(name string) bool {
	entry, ok := replRegistry[name]
	if !ok {
		return false
	}
	return entry.needsPage
}
