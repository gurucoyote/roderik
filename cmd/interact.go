package cmd

import (
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"roderik/internal/browserdriver"
)

var ClickCmd = &cobra.Command{
	Use:   "click",
	Short: "Click on the current element",
	Run: func(cmd *cobra.Command, args []string) {
		if err := replClick(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

var RClickCmd = &cobra.Command{
	Use:   "rclick",
	Short: "Right click on the current element",
	Run: func(cmd *cobra.Command, args []string) {
		if err := replRClick(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

var TypeCmd = &cobra.Command{
	Use:   "type",
	Short: "Type text into the current element",
	Run: func(cmd *cobra.Command, args []string) {
		if err := replType(args); err != nil {
			fmt.Println("Error:", err)
		}
	},
}

func navigateViaHrefFallback(clickErr error) bool {
	if Page == nil {
		return false
	}
	hrefAttr, err := CurrentElement.Attribute("href")
	if err != nil || hrefAttr == nil {
		return triggerSyntheticClick(clickErr)
	}
	href := strings.TrimSpace(*hrefAttr)
	if href == "" {
		return triggerSyntheticClick(clickErr)
	}

	base := ""
	if Page != nil {
		if info, infoErr := Page.Info(); infoErr == nil {
			base = info.URL
		} else if Verbose {
			fmt.Fprintf(os.Stderr, "warning: failed to fetch current page info: %v\n", infoErr)
		}
	}
	resolved, err := resolveURL(base, href)
	if err != nil || resolved == "" {
		return triggerSyntheticClick(clickErr)
	}

	page, loadErr := LoadURL(resolved)
	if loadErr != nil {
		fmt.Println("Error clicking on the current element:", clickErr)
		fmt.Println("Fallback navigation failed:", loadErr)
		return true
	}
	Page = page
	if Verbose {
		fmt.Fprintf(os.Stderr, "fallback navigated via href to %s\n", resolved)
	}
	return true
}

func triggerSyntheticClick(clickErr error) bool {
	if CurrentElement == nil {
		return false
	}
	if _, err := CurrentElement.Eval(`() => {
	  const el = this;
	  if (typeof el.click === 'function') {
	    el.click();
	  } else {
	    el.dispatchEvent(new MouseEvent('click', { bubbles: true }));
	  }
	}`); err != nil {
		fmt.Println("Error clicking on the current element:", clickErr)
		fmt.Println("Synthetic click failed:", err)
		return true
	}
	return true
}

func resolveURL(base, href string) (string, error) {
	u, err := url.Parse(href)
	if err != nil {
		return "", err
	}
	if u.IsAbs() {
		return u.String(), nil
	}
	if strings.TrimSpace(base) == "" {
		return "", fmt.Errorf("cannot resolve relative URL %q without a base", href)
	}
	baseURL, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	return baseURL.ResolveReference(u).String(), nil
}

func setValueViaJS(el *browserdriver.Element, value string) bool {
	if el == nil {
		return false
	}
	_, err := el.Eval(`value => {
	  const el = this;
	  if (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement) {
	    el.focus();
	    const prototype = Object.getPrototypeOf(el);
	    const descriptor = Object.getOwnPropertyDescriptor(prototype, 'value');
	    if (descriptor && descriptor.set) {
	      descriptor.set.call(el, value);
	    } else {
	      el.value = value;
	    }
	    ['input','change'].forEach(type => {
	      el.dispatchEvent(new Event(type, { bubbles: true }));
	    });
	  } else {
	    el.textContent = value;
	  }
	}`, value)
	if err != nil {
		fmt.Println("Fallback typing failed:", err)
		return false
	}
	return true
}
