package cmd

type replCommand struct {
	needsPage bool
	run       func(args []string) error
}

var replRegistry = map[string]replCommand{
	// interactive navigation
	"elem":   {needsPage: true, run: replElem},
	"body":   {needsPage: true, run: replBody},
	"head":   {needsPage: true, run: replHead},
	"search": {needsPage: true, run: replSearch},
	"find":   {needsPage: true, run: replFind},
	"first":  {needsPage: true, run: replFirst},
	"last":   {needsPage: true, run: replLast},
	"next":   {needsPage: true, run: replNext},
	"ns":     {needsPage: true, run: replNs},
	"prev":   {needsPage: true, run: replPrev},
	"ps":     {needsPage: true, run: replPs},
	"walk":   {needsPage: true, run: replWalk},
	"child":  {needsPage: true, run: replChild},
	"parent": {needsPage: true, run: replParent},

	// element interaction
	"click":  {needsPage: true, run: replClick},
	"rclick": {needsPage: true, run: replRClick},
	"type":   {needsPage: true, run: replType},

	// inspection
	"box":            {needsPage: true, run: replBox},
	"text":           {needsPage: true, run: replText},
	"html":           {needsPage: true, run: replHTML},
	"describe":       {needsPage: true, run: replDescribe},
	"xpath":          {needsPage: true, run: replXPath},
	"computedstyles": {needsPage: true, run: replComputedStyles},
	"computed-style": {needsPage: true, run: replComputedStyles},

	// a11y helpers
	"quax":        {needsPage: true, run: replQuax},
	"pick":        {needsPage: true, run: replPick},
	"markdown":    {needsPage: true, run: replMarkdown},
	"to_markdown": {needsPage: true, run: replMarkdown},

	// ai chat
	"ai":   {needsPage: true, run: replAI},
	"chat": {needsPage: true, run: replAI},

	// session helpers
	"reload": {needsPage: true, run: replReload},
	"set":    {needsPage: false, run: replSet},
	"clear":  {needsPage: false, run: replClear},
	"cls":    {needsPage: false, run: replClear},
	"exit":   {needsPage: false, run: replExit},
	"q":      {needsPage: false, run: replExit},
	"bye":    {needsPage: false, run: replExit},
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
