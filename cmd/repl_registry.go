package cmd

type replCommand struct {
	needsPage bool
	run       func(args []string) error
	usage     string
}

var replHelpPlaceholder = replCommand{needsPage: false, usage: "help"}

var replRegistry = map[string]replCommand{
	// interactive navigation
	"elem":   {needsPage: true, run: replElem, usage: "elem <selector>"},
	"body":   {needsPage: true, run: replBody, usage: "body"},
	"head":   {needsPage: true, run: replHead, usage: "head [level]"},
	"search": {needsPage: true, run: replSearch, usage: "search <selector>"},
	"find":   {needsPage: true, run: replFind, usage: "find <substring>"},
	"first":  {needsPage: true, run: replFirst, usage: "first"},
	"last":   {needsPage: true, run: replLast, usage: "last"},
	"next":   {needsPage: true, run: replNext, usage: "next"},
	"ns":     {needsPage: true, run: replNs, usage: "ns"},
	"prev":   {needsPage: true, run: replPrev, usage: "prev"},
	"ps":     {needsPage: true, run: replPs, usage: "ps"},
	"walk":   {needsPage: true, run: replWalk, usage: "walk [--steps <n>]"},
	"child":  {needsPage: true, run: replChild, usage: "child"},
	"parent": {needsPage: true, run: replParent, usage: "parent"},

	// element interaction
	"click":  {needsPage: true, run: replClick, usage: "click"},
	"rclick": {needsPage: true, run: replRClick, usage: "rclick"},
	"type":   {needsPage: true, run: replType, usage: "type <text>"},

	// inspection
	"box":            {needsPage: true, run: replBox, usage: "box"},
	"text":           {needsPage: true, run: replText, usage: "text [length]"},
	"html":           {needsPage: true, run: replHTML, usage: "html [url]"},
	"describe":       {needsPage: true, run: replDescribe, usage: "describe"},
	"xpath":          {needsPage: true, run: replXPath, usage: "xpath"},
	"computedstyles": {needsPage: true, run: replComputedStyles, usage: "computedstyles"},
	"computed-style": {needsPage: true, run: replComputedStyles, usage: "computedstyles"},

	// a11y helpers
	"quax":        {needsPage: true, run: replQuax, usage: "quax [-j|--json] [url]"},
	"pick":        {needsPage: true, run: replPick, usage: "pick <node-id>"},
	"markdown":    {needsPage: true, run: replMarkdown, usage: "markdown [url]"},
	"to_markdown": {needsPage: true, run: replMarkdown, usage: "markdown [url]"},

	// ai chat
	"ai":   {needsPage: true, run: replAI, usage: "ai [flags] <prompt>"},
	"chat": {needsPage: true, run: replAI, usage: "ai [flags] <prompt>"},

	// session helpers
	"reload": {needsPage: true, run: replReload, usage: "reload"},
	"set":    {needsPage: false, run: replSet, usage: "set <flag> [value]"},
	"clear":  {needsPage: false, run: replClear, usage: "clear"},
	"cls":    {needsPage: false, run: replClear, usage: "clear"},
	"exit":   {needsPage: false, run: replExit, usage: "exit"},
	"q":      {needsPage: false, run: replExit, usage: "exit"},
	"bye":    {needsPage: false, run: replExit, usage: "exit"},

	// help
	"help": replHelpPlaceholder,
	"?":    replHelpPlaceholder,
}

func replCommandFor(name string) (replCommand, bool) {
	command, ok := replRegistry[name]
	return command, ok
}

func withReplRegistry(fn func(map[string]replCommand)) {
	original := replRegistry
	defer func() {
		replRegistry = original
	}()
	fn(replRegistry)
}
