package cmd

type replCommand struct {
	needsPage bool
	run       func(args []string) error
	usage     string
	short     string
}

var replRegistry = map[string]replCommand{
	// interactive navigation
	"elem":   {needsPage: true, run: replElem, usage: "elem <selector>", short: ElemCmd.Short},
	"body":   {needsPage: true, run: replBody, usage: "body", short: BodyCmd.Short},
	"head":   {needsPage: true, run: replHead, usage: "head [level]", short: HeadCmd.Short},
	"search": {needsPage: true, run: replSearch, usage: "search <selector>", short: SearchCmd.Short},
	"find":   {needsPage: true, run: replFind, usage: "find <substring>", short: FindCmd.Short},
	"first":  {needsPage: true, run: replFirst, usage: "first", short: FirstCmd.Short},
	"last":   {needsPage: true, run: replLast, usage: "last", short: LastCmd.Short},
	"next":   {needsPage: true, run: replNext, usage: "next", short: NextCmd.Short},
	"ns":     {needsPage: true, run: replNs, usage: "ns", short: NsCmd.Short},
	"prev":   {needsPage: true, run: replPrev, usage: "prev", short: PrevCmd.Short},
	"ps":     {needsPage: true, run: replPs, usage: "ps", short: PsCmd.Short},
	"walk":   {needsPage: true, run: replWalk, usage: "walk [--steps <n>]", short: WalkCmd.Short},
	"child":  {needsPage: true, run: replChild, usage: "child", short: ChildCmd.Short},
	"parent": {needsPage: true, run: replParent, usage: "parent", short: ParentCmd.Short},

	// element interaction
	"click":  {needsPage: true, run: replClick, usage: "click", short: ClickCmd.Short},
	"rclick": {needsPage: true, run: replRClick, usage: "rclick", short: RClickCmd.Short},
	"type":   {needsPage: true, run: replType, usage: "type <text>", short: TypeCmd.Short},

	// inspection
	"box":            {needsPage: true, run: replBox, usage: "box", short: BoxCmd.Short},
	"text":           {needsPage: true, run: replText, usage: "text [length]", short: TextCmd.Short},
	"html":           {needsPage: true, run: replHTML, usage: "html [url]", short: HtmlCmd.Short},
	"describe":       {needsPage: true, run: replDescribe, usage: "describe", short: DescribeCmd.Short},
	"xpath":          {needsPage: true, run: replXPath, usage: "xpath", short: XPathCmd.Short},
	"computedstyles": {needsPage: true, run: replComputedStyles, usage: "computedstyles", short: ComputedStyleCmd.Short},
	"computed-style": {needsPage: true, run: replComputedStyles, usage: "computedstyles", short: ComputedStyleCmd.Short},

	// a11y helpers
	"quax":        {needsPage: true, run: replQuax, usage: "quax [-j|--json] [url]", short: quaxCmd.Short},
	"pick":        {needsPage: true, run: replPick, usage: "pick <node-id>", short: pickCmd.Short},
	"markdown":    {needsPage: true, run: replMarkdown, usage: "markdown [url]", short: markdownCmd.Short},
	"to_markdown": {needsPage: true, run: replMarkdown, usage: "markdown [url]", short: markdownCmd.Short},

	// ai chat
	"ai":   {needsPage: true, run: replAI, usage: "ai [flags] <prompt>", short: aiCmd.Short},
	"chat": {needsPage: true, run: replAI, usage: "ai [flags] <prompt>", short: aiCmd.Short},

	// session helpers
	"reload": {needsPage: true, run: replReload, usage: "reload", short: ReloadCmd.Short},
	"set":    {needsPage: false, run: replSet, usage: "set <flag> [value]", short: SetCmd.Short},
	"clear":  {needsPage: false, run: replClear, usage: "clear", short: ClearCmd.Short},
	"cls":    {needsPage: false, run: replClear, usage: "clear", short: ClearCmd.Short},
	"exit":   {needsPage: false, run: replExit, usage: "exit", short: ExitCmd.Short},
	"q":      {needsPage: false, run: replExit, usage: "exit", short: ExitCmd.Short},
	"bye":    {needsPage: false, run: replExit, usage: "exit", short: ExitCmd.Short},

	// help
	"help": {needsPage: false, run: nil, usage: "help", short: "Show REPL help"},
	"?":    {needsPage: false, run: nil, usage: "help", short: "Show REPL help"},
	"open": {needsPage: true, run: replOpen, usage: "open <url>", short: "Open a URL in the current session"},
	"go":   {needsPage: true, run: replOpen, usage: "open <url>", short: "Open a URL in the current session"},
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
