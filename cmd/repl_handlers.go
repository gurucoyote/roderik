package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/headlesslab/wand/lib/proto"
	"github.com/spf13/pflag"
	"roderik/internal/ai/profile"
	"roderik/internal/browserdriver"
)

type aiOptions struct {
	historyWindow   int
	modelProfile    string
	printConfigPath bool
}

func replElem(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("elem requires a selector")
	}
	if !hasCurrentElement() {
		return nil
	}
	selector := args[0]
	element, err := CurrentElement.Element(selector)
	if err != nil && Page != nil {
		element, err = Page.Element(selector)
	}
	if err != nil {
		fmt.Println("Error navigating to the element:", err)
		return nil
	}
	CurrentElement = element
	fmt.Println("Navigated to the element.")
	ReportElement(CurrentElement)
	return nil
}

func replBody(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("body takes no arguments")
	}
	bodyElement, err := Page.Element("body")
	if err != nil {
		fmt.Println("Error navigating to the document's body:", err)
		return nil
	}
	CurrentElement = bodyElement
	fmt.Println("Navigated to the document's body.")
	ReportElement(CurrentElement)
	return nil
}

func replHead(args []string) error {
	if len(args) > 1 {
		return fmt.Errorf("head takes at most one level argument")
	}
	selector := "h1, h2, h3, h4, h5, h6"
	if len(args) > 0 {
		selector = fmt.Sprintf("h%s", args[0])
	}
	headings, err := queryElementsFunc(Page, selector)
	if err != nil {
		fmt.Println("Error finding headings:", err)
		return nil
	}

	// setup navigable heading list
	elementList = headings
	if len(elementList) > 0 {
		currentIndex = 0
		CurrentElement = elementList[currentIndex]
	}
	ReportElement(CurrentElement)
	return nil
}

func replSearch(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("search requires a selector")
	}
	selector := args[0]
	elements, err := queryElementsFunc(Page, selector)
	if err != nil {
		fmt.Println("Error searching for elements:", err)
		return nil
	}
	elementList = elements
	if len(elementList) > 0 {
		currentIndex = 0
		CurrentElement = elementList[currentIndex]
		fmt.Println("Found elements. Navigated to the first element.")
		ReportElement(CurrentElement)
	} else {
		fmt.Println("No elements found.")
	}
	return nil
}

func replFind(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("find requires a substring")
	}
	substr := args[0]

	// grab every element on the page
	all, err := queryElementsFunc(Page, "*")
	if err != nil {
		fmt.Println("Error fetching elements:", err)
		return nil
	}

	// JS snippet to grab only this element's direct text nodes
	const ownTextJS = `
      () => Array.from(this.childNodes)
        .filter(n => n.nodeType === 3)
        .map(n => n.nodeValue.trim())
        .filter(Boolean)
        .join(' ')
    `

	// filter for those whose own text nodes include our substring
	var matches []*browserdriver.Element
	for _, el := range all {
		rv, err := el.Eval(ownTextJS)
		if err != nil {
			if Verbose {
				fmt.Fprintf(os.Stderr, "warning: skipping element after eval error: %v\n", err)
			}
			continue
		}
		txt := rv.Value.Str()
		if strings.Contains(txt, substr) {
			matches = append(matches, el)
		}
	}

	// replace the global list
	elementList = matches

	if len(elementList) == 0 {
		fmt.Println("No elements found.")
		return nil
	}

	currentIndex = 0
	CurrentElement = elementList[0]
	fmt.Printf("Found %d matching elements. Navigated to the first one.\n", len(elementList))
	ReportElement(CurrentElement)
	return nil
}

func replFirst(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("first takes no arguments")
	}
	if len(elementList) == 0 {
		fmt.Println("Element list is empty. Please perform a search first.")
		return nil
	}
	currentIndex = 0
	CurrentElement = elementList[currentIndex]
	fmt.Println("Navigated to the first element.")
	ReportElement(CurrentElement)
	return nil
}

func replLast(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("last takes no arguments")
	}
	if len(elementList) == 0 {
		fmt.Println("Element list is empty. Please perform a search first.")
		return nil
	}
	currentIndex = len(elementList) - 1
	CurrentElement = elementList[currentIndex]
	fmt.Println("Navigated to the last element.")
	ReportElement(CurrentElement)
	return nil
}

func replNext(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("next takes no arguments")
	}
	if len(elementList) == 0 {
		fmt.Println("Element list is empty. Please perform a search first.")
		return nil
	}
	if currentIndex < len(elementList)-1 {
		currentIndex++
		CurrentElement = elementList[currentIndex]
		fmt.Println("Navigated to the next element.")
		ReportElement(CurrentElement)
	} else {
		fmt.Println("Already at the last element.")
	}
	return nil
}

func replPrev(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("prev takes no arguments")
	}
	if len(elementList) == 0 {
		fmt.Println("Element list is empty. Please perform a search first.")
		return nil
	}
	if currentIndex > 0 {
		currentIndex--
		CurrentElement = elementList[currentIndex]
		fmt.Println("Navigated to the previous element.")
		ReportElement(CurrentElement)
	} else {
		fmt.Println("Already at the first element.")
	}
	return nil
}

func replNs(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("ns takes no arguments")
	}
	if !hasCurrentElement() {
		return nil
	}
	// ReportElement(CurrentElement)
	nextElement, err := CurrentElement.Next()
	if err != nil {
		fmt.Println("Error navigating to the next element:", err)
		return nil
	}
	CurrentElement = nextElement
	ReportElement(nextElement)
	return nil
}

func replPs(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("ps takes no arguments")
	}
	if !hasCurrentElement() {
		return nil
	}
	prevElement, err := CurrentElement.Previous()
	if err != nil {
		fmt.Println("Error navigating to the previous element:", err)
		return nil
	}
	CurrentElement = prevElement
	ReportElement(prevElement)
	return nil
}

func replWalk(args []string) error {
	steps := 4
	if len(args) == 1 {
		parsed, err := strconv.Atoi(args[0])
		if err != nil {
			return fmt.Errorf("walk steps must be an integer")
		}
		steps = parsed
	} else if len(args) == 2 {
		if args[0] != "--steps" && args[0] != "-s" {
			return fmt.Errorf("walk expects --steps <n>")
		}
		parsed, err := strconv.Atoi(args[1])
		if err != nil {
			return fmt.Errorf("walk steps must be an integer")
		}
		steps = parsed
	} else if len(args) > 2 {
		return fmt.Errorf("walk expects at most two arguments")
	}
	if CurrentElement == nil {
		return nil
	}
	if steps < 0 {
		steps = -steps
		for i := 0; i < steps; i++ {
			_ = replPs(nil)
		}
		return nil
	}
	for i := 0; i < steps; i++ {
		_ = replNs(nil)
	}
	return nil
}

func replChild(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("child takes no arguments")
	}
	if !hasCurrentElement() {
		return nil
	}
	childElement, err := CurrentElement.Element(":first-child")
	if err != nil {
		fmt.Println("Error navigating to the child element:", err)
		return nil
	}
	CurrentElement = childElement
	fmt.Println("Navigated to the child element.")
	ReportElement(CurrentElement)
	return nil
}

func replParent(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("parent takes no arguments")
	}
	if !hasCurrentElement() {
		return nil
	}
	parentElement, err := CurrentElement.Parent()
	if err != nil {
		fmt.Println("Error navigating to the parent element:", err)
		return nil
	}
	CurrentElement = parentElement
	fmt.Println("Navigated to the parent element.")
	ReportElement(CurrentElement)
	return nil
}

func replClick(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("click takes no arguments")
	}
	if !hasCurrentElement() {
		return nil
	}
	if err := CurrentElement.Click(proto.InputMouseButtonLeft, 1); err != nil {
		if !navigateViaHrefFallback(err) {
			fmt.Println("Error clicking on the current element:", err)
		}
		return nil
	}
	return nil
}

func replRClick(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("rclick takes no arguments")
	}
	if !hasCurrentElement() {
		return nil
	}
	err := CurrentElement.Click(proto.InputMouseButtonRight, 1)
	if err != nil {
		fmt.Println("Error right clicking on the current element:", err)
		return nil
	}
	return nil
}

func replType(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("type requires text")
	}
	if !hasCurrentElement() {
		return nil
	}
	text := strings.Join(args, " ")
	text = strings.TrimSpace(text)
	if l := len(text); l >= 2 {
		if (text[0] == '"' && text[l-1] == '"') || (text[0] == '\'' && text[l-1] == '\'') {
			text = text[1 : l-1]
		}
	}
	if err := CurrentElement.Timeout(2 * time.Second).Input(text); err != nil {
		if !setValueViaJS(CurrentElement, text) {
			fmt.Println("Error typing into the current element:", err)
		}
		return nil
	}
	return nil
}

func replBox(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("box takes no arguments")
	}
	if !hasCurrentElement() {
		return nil
	}
	if err := Box(CurrentElement); err != nil {
		fmt.Println("Error getting box:", err)
	}
	return nil
}

func replText(args []string) error {
	if len(args) > 1 {
		return fmt.Errorf("text takes at most one length argument")
	}
	if !hasCurrentElement() {
		return nil
	}
	text, err := CurrentElement.Text()
	if err != nil {
		fmt.Println("Error getting text:", err)
		return nil
	}
	if len(args) > 0 {
		length, err := strconv.Atoi(args[0])
		if err != nil {
			fmt.Println("Error: Invalid length argument")
			return nil
		}
		if length < len(text) {
			text = text[:length]
		}
	}
	fmt.Println(text)
	return nil
}

func replHTML(args []string) error {
	if len(args) > 1 {
		return fmt.Errorf("html takes at most one url argument")
	}
	if len(args) > 0 {
		url := args[0]
		if isValidURL(url) {
			newPage, err := LoadURL(url)
			if err != nil {
				fmt.Println("Error loading URL:", err)
				return nil
			}
			Page = newPage
			el, err := Page.Element("html")
			if err != nil {
				fmt.Println("Error selecting <html> element:", err)
				return nil
			}
			CurrentElement = el
		}
	}
	if !hasCurrentElement() {
		return nil
	}
	html, err := CurrentElement.HTML()
	if err != nil {
		fmt.Println("Error getting HTML:", err)
		return nil
	}
	fmt.Println(html)
	return nil
}

func replDescribe(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("describe takes no arguments")
	}
	if !hasCurrentElement() {
		return nil
	}
	// Get the element's properties
	elementProperties, err := CurrentElement.Describe(0, true) // depth:0, pierce:false
	if err != nil {
		fmt.Println("Error describing element:", err)
		return nil
	}
	// Convert elementProperties to a JSON string with indentation
	jsonString, err := json.MarshalIndent(elementProperties, "", "  ")
	if err != nil {
		fmt.Println("Error converting to JSON:", err)
		return nil
	}
	fmt.Println(string(jsonString))
	return nil
}

func replXPath(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("xpath takes no arguments")
	}
	if !hasCurrentElement() {
		return nil
	}
	xpath, err := CurrentElement.GetXPath(true) // true for optimized xpath
	if err != nil {
		fmt.Println("Error getting xpath:", err)
		return nil
	}
	fmt.Println(xpath)
	return nil
}

func replComputedStyles(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("computedstyles takes no arguments")
	}
	if !hasCurrentElement() {
		fmt.Println("No current element selected.")
		return nil
	}
	styles, err := CurrentElement.Eval(`() => {
		// Get the computed style for the element
		var style = window.getComputedStyle(this);
		var styleObject = {};
		// Iterate over each style
		for (var i = 0; i < style.length; i++) {
			var prop = style[i];
			var value = style.getPropertyValue(prop);
			// Only add the style to the object if it has a value
			if (value) {
				styleObject[prop] = value;
			}
		}
		return styleObject;
	}`)
	if err != nil {
		fmt.Println("Error computing styles:", err)
		return nil
	}
	fmt.Println(PrettyFormat(styles.Value))
	return nil
}

func replQuax(args []string) error {
	opts, remaining, err := parseQuaxArgs(args)
	if err != nil {
		return err
	}
	url := ""
	if len(remaining) > 0 {
		url = remaining[0]
	}
	return runQuax(url, opts.outputJSON)
}

type quaxOptions struct {
	outputJSON bool
}

func parseQuaxArgs(args []string) (quaxOptions, []string, error) {
	var opts quaxOptions
	remaining := make([]string, 0, len(args))
	for _, arg := range args {
		switch arg {
		case "-j", "--json":
			opts.outputJSON = true
		default:
			if strings.HasPrefix(arg, "-") {
				return opts, nil, fmt.Errorf("unknown flag: %s", arg)
			}
			remaining = append(remaining, arg)
		}
	}
	if len(remaining) > 1 {
		return opts, nil, fmt.Errorf("quax takes at most one url argument")
	}
	return opts, remaining, nil
}

func runQuax(url string, outputJSON bool) error {
	if url != "" {
		if isValidURL(url) {
			newPage, err := LoadURL(url)
			if err != nil {
				fmt.Println("Error loading URL:", err)
				return nil
			}
			Page = newPage
			body, err := Page.Element("body")
			if err != nil {
				fmt.Println("Error selecting <body> element:", err)
				return nil
			}
			CurrentElement = body
		} else {
			return fmt.Errorf("invalid url: %s", url)
		}
	}
	if !hasCurrentElement() {
		return nil
	}
	// enable Accessibility domain so AX commands (quax/to_markdown) work over remote-debug
	if err := (proto.AccessibilityEnable{}).Call(Page); err != nil {
		fmt.Println("Error enabling Accessibility domain:", err)
	}
	// Get the element's properties
	elementProperties, err := CurrentElement.Describe(0, false) // depth:0, pierce:false
	if err != nil {
		fmt.Println("Error describing element:", err)
		return nil
	}

	// Query the accessibility tree for this element
	queryAXTree, err := proto.AccessibilityQueryAXTree{
		BackendNodeID: elementProperties.BackendNodeID,
		// I think we can specify a depth, not sure if it makes sense to da that here
	}.Call(Page)
	if err != nil {
		fmt.Println("Error querying accessibility tree:", err)
		return nil
	}
	if outputJSON {
		// debug: print the tree as json
		treeJSON, err := json.MarshalIndent(queryAXTree, "", "  ")
		if err != nil {
			fmt.Println("Error converting node to JSON:", err)
			return nil
		}
		fmt.Println(string(treeJSON))
		return nil
	}
	// Iterate over the Nodes of the queried tree and output relevant info
	for _, node := range queryAXTree.Nodes {
		// Filter out any nodes that have ignore set to true
		if node.Ignored {
			continue
		}
		if Verbose {
			fmt.Println("Node ID:", node.NodeID, "Type:", reflect.TypeOf(node.NodeID))
			fmt.Println("Backend DOM Node ID:", node.BackendDOMNodeID, "Type:", reflect.TypeOf(node.BackendDOMNodeID))
			fmt.Println("Role:", node.Role.Value)
			fmt.Println("Parent ID:", node.ParentID)
			if node.Name != nil {
				fmt.Println("Name:", node.Name.Value)
			}
			fmt.Println("Number of children:", len(node.ChildIDs))
			fmt.Println("Child IDs:", node.ChildIDs)
		} else {
			switch node.Role.Value.String() {
			case "LineBreak":
			case "generic":
			case "InlineTextBox":
			case "paragraph":
				fmt.Println("\n", node.Name.Value)
			case "separator":
				fmt.Println("---")
			case "listitem":
				fmt.Print("- ")
			case "link":
				fmt.Print(node.Role.Value.String(), "(", node.BackendDOMNodeID, ") ")
			case "button", "textbox":
				fmt.Print(node.Role.Value.String(), "(", node.BackendDOMNodeID, ") ")
				fmt.Println(node.Name.Value)
			case "LabelText":
				fmt.Print("Label: ")
			case "StaticText":
				fmt.Println(node.Name.Value)
			default:
				fmt.Print(node.Role.Value.String(), ": ")
				// fmt.Println(node.Name.Value)
			}
			if node.Name != nil {
			}
		}
	}
	return nil
}

func replPick(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("pick requires a node id")
	}
	return runPick(args[0])
}

func runPick(id string) error {
	nodeID, err := strconv.Atoi(id)
	if err != nil {
		fmt.Println("Error converting node ID to integer:", err)
		return nil
	}
	obj, err := proto.DOMResolveNode{
		BackendNodeID: proto.DOMBackendNodeID(nodeID),
	}.Call(Page)
	if err != nil {
		fmt.Println(err)
		return nil
	}

	CurrentElement, err = Page.ElementFromObject(obj.Object)
	if err != nil {
		fmt.Println(err)
		return nil
	}
	ReportElement(CurrentElement)
	return nil
}

func replMarkdown(args []string) error {
	if len(args) > 1 {
		return fmt.Errorf("markdown takes at most one url argument")
	}
	url := ""
	if len(args) == 1 {
		url = args[0]
	}
	return runMarkdown(url)
}

func runMarkdown(url string) error {
	if url != "" {
		if isValidURL(url) {
			newPage, err := LoadURL(url)
			if err != nil {
				fmt.Println("Error loading URL:", err)
				return nil
			}
			Page = newPage
			el, err := Page.Element("html")
			if err != nil {
				fmt.Println("Error selecting <html> element:", err)
				return nil
			}
			CurrentElement = el
		} else {
			return fmt.Errorf("invalid url: %s", url)
		}
	}
	if !hasCurrentElement() {
		return nil
	}
	// enable Accessibility domain so AX commands (quax/to_markdown) work over remote-debug
	if err := (proto.AccessibilityEnable{}).Call(Page); err != nil {
		fmt.Println("Error enabling Accessibility domain:", err)
	}
	props, err := CurrentElement.Describe(0, false)
	if err != nil {
		fmt.Println("Error describing element:", err)
		return nil
	}
	tree, err := proto.AccessibilityQueryAXTree{BackendNodeID: props.BackendNodeID}.Call(Page)
	if err != nil {
		fmt.Println("Error querying accessibility tree:", err)
		return nil
	}
	md := convertAXTreeToMarkdown(tree, Page)
	fmt.Print(md)
	return nil
}

func replOpen(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("open requires a url")
	}
	targetURL := args[0]
	Page, err := LoadURL(targetURL)
	if err != nil {
		fmt.Println("Error loading URL:", err)
		return nil
	}

	headings, err := queryElementsFunc(Page, "h1, h2, h3, h4, h5, h6")
	if err != nil {
		if Verbose {
			fmt.Println("Error finding headings:", err)
		}
		headings = nil
	}
	elementList = headings
	if len(elementList) > 0 {
		currentIndex = 0
		CurrentElement = elementList[currentIndex]
		return nil
	}
	CurrentElement, err = Page.Element("body")
	if err != nil {
		fmt.Println("Page seems to have no body:", err)
		return nil
	}
	return nil
}

func replReload(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("reload takes no arguments")
	}
	info, err := Page.Info()
	if err != nil {
		fmt.Println("Error retrieving current page info:", err)
		return nil
	}
	currentURL := info.URL
	_, err = LoadURL(currentURL)
	if err != nil {
		fmt.Println("Error reloading URL:", err)
		return nil
	}
	fmt.Println("Page reloaded successfully.")
	return nil
}

func replSet(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("set requires a flag name")
	}
	flagName := args[0]
	flag := RootCmd.PersistentFlags().Lookup(flagName)
	if flag == nil {
		fmt.Println("Error: unknown flag:", flagName)
		return nil
	}
	var newValue string
	if len(args) > 1 {
		newValue = args[1]
	} else if flag.Value.Type() == "bool" {
		oldValue, _ := strconv.ParseBool(flag.Value.String())
		newValue = strconv.FormatBool(!oldValue)
	} else {
		fmt.Println("Error: no value provided for non-boolean flag:", flagName)
		return nil
	}
	if err := flag.Value.Set(newValue); err != nil {
		fmt.Println("Error setting flag:", err)
		return nil
	}
	fmt.Println("Set", flagName, "to", flag.Value)
	return nil
}

func replClear(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("clear takes no arguments")
	}
	if runtime.GOOS == "windows" {
		cmd := exec.Command("cmd", "/c", "cls")
		cmd.Stdout = os.Stdout
		_ = cmd.Run()
		return nil
	}
	cmd := exec.Command("clear")
	cmd.Stdout = os.Stdout
	_ = cmd.Run()
	return nil
}

func replExit(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("exit takes no arguments")
	}
	fmt.Println("Goodbye!")
	if Browser != nil {
		if err := Browser.Close(); err != nil && Verbose {
			fmt.Fprintf(os.Stderr, "warning: failed to close browser: %v\n", err)
		}
	}
	Browser = nil
	Page = nil
	CurrentElement = nil
	os.Exit(0)
	return nil
}

func replAI(args []string) error {
	opts := aiOptions{
		historyWindow:   defaultAIHistoryWindow,
		modelProfile:    "",
		printConfigPath: false,
	}
	fs := pflag.NewFlagSet("ai", pflag.ContinueOnError)
	fs.IntVar(&opts.historyWindow, "history-window", defaultAIHistoryWindow, "")
	fs.StringVarP(&opts.modelProfile, "model", "m", "", "")
	fs.BoolVar(&opts.printConfigPath, "print-config-path", false, "")
	fs.SetInterspersed(true)
	if err := fs.Parse(args); err != nil {
		return err
	}
	return runAIWithOptions(context.Background(), fs.Args(), opts)
}

func runAIWithOptions(ctx context.Context, args []string, opts aiOptions) error {
	input := strings.TrimSpace(strings.Join(args, " "))
	if opts.printConfigPath {
		path := profile.DefaultConfigPath()
		if strings.TrimSpace(path) == "" {
			return fmt.Errorf("unable to determine config directory; set RODERIK_HOME or run inside a user context with a home directory")
		}
		fmt.Println(path)
		return nil
	}
	if input == "" {
		return fmt.Errorf("ai command requires a prompt; try `roderik ai inspect the login form`")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	session, err := ensureChatSession()
	if err != nil {
		return err
	}
	session.SetHistoryWindow(opts.historyWindow)
	ctx, cancel := context.WithTimeout(ctx, defaultAIRequestTimeout)
	defer cancel()
	reply, err := session.Send(ctx, input)
	if err != nil {
		return err
	}
	if reply != "" {
		fmt.Println(reply)
	}
	return nil
}

func replHelp(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("help takes no arguments")
	}
	entries := make([]string, 0, len(replRegistry))
	for name, cmd := range replRegistry {
		usage := cmd.usage
		if usage == "" {
			usage = name
		}
		short := cmd.short
		if short == "" {
			short = "No description"
		}
		entries = append(entries, fmt.Sprintf("%s\t%s\tusage: %s", name, short, usage))
	}
	sort.Strings(entries)
	fmt.Println("REPL commands:")
	for _, entry := range entries {
		fmt.Println(" ", entry)
	}
	return nil
}
