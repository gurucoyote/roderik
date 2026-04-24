package intent

import (
	"encoding/json"
	"fmt"
)

// IntentScoringJS returns a JavaScript IIFE that scores page elements
// against the given intent. If scopeSelector is non-empty, scoring is
// restricted to descendants of that selector.
func IntentScoringJS(intentName string, scopeSelector string) (string, error) {
	if !IsValidIntent(intentName) {
		return "", fmt.Errorf("unknown intent %q; valid: %v", intentName, ValidIntents)
	}
	intentJSON, _ := json.Marshal(intentName)
	scopeJSON := "null"
	if scopeSelector != "" {
		b, _ := json.Marshal(scopeSelector)
		scopeJSON = string(b)
	}
	return fmt.Sprintf(intentScoringTemplate, intentJSON, scopeJSON), nil
}

// intentScoringTemplate is the JS IIFE shared between find-best and act.
// It must be formatted with two arguments: intentJSON (string) and scopeJSON (string|null).
const intentScoringTemplate = `(() => {
    const intent = %s;
    const scopeSel = %s;

    const root = scopeSel ? document.querySelector(scopeSel) : document;
    if (!root) throw new Error('scope element not found: ' + scopeSel);

    const interactiveSel = 'a, button, input, select, textarea, [role=button], [role=link], [role=menuitem], ' +
        '[role=tab], [role=search], [role=searchbox], [tabindex], [onclick]';
    const candidates = Array.from(root.querySelectorAll(interactiveSel));

    function isVisible(el) {
        if (el.hidden || el.disabled) return false;
        const rect = el.getBoundingClientRect();
        if (rect.width === 0 && rect.height === 0) return false;
        const style = getComputedStyle(el);
        if (style.display === 'none' || style.visibility === 'hidden' || parseFloat(style.opacity) === 0) return false;
        return true;
    }

    function getText(el) {
        // Combine all label sources so scorers don't need to || chain
        // which breaks because textContent is always a string.
        const parts = [
            (el.textContent || '').trim().substring(0, 100),
            (el.value || '').trim().substring(0, 100),
            (el.getAttribute('aria-label') || '').trim().substring(0, 100),
            (el.placeholder || '').trim().substring(0, 100),
            (el.name || '').trim(),
        ].filter(Boolean);
        return parts.join(' ').toLowerCase();
    }

    function getAriaLabel(el) {
        return (el.getAttribute('aria-label') || '').toLowerCase();
    }

    function getRole(el) {
        return (el.getAttribute('role') || '').toLowerCase();
    }

    function buildSelector(el) {
        if (el.id) return '#' + CSS.escape(el.id);
        const tag = el.tagName.toLowerCase();
        const testId = el.getAttribute('data-testid');
        if (testId) return tag + '[data-testid=' + JSON.stringify(testId) + ']';
        if (el.name) {
            const sel = tag + '[name=' + JSON.stringify(el.name) + ']';
            if (document.querySelectorAll(sel).length === 1) return sel;
        }
        if (el.type) {
            const sel = tag + '[type=' + JSON.stringify(el.type) + ']';
            if (document.querySelectorAll(sel).length === 1) return sel;
        }
        const all = Array.from(document.querySelectorAll(tag));
        const idx = all.indexOf(el);
        // Build a selector relative to the element's parent using nth-of-type
        // which counts same-tag siblings, not global document position.
        const parent = el.parentElement;
        if (parent) {
            const siblings = Array.from(parent.querySelectorAll(':scope > ' + tag));
            const sibIdx = siblings.indexOf(el);
            if (sibIdx >= 0) {
                const parentSel = parent.id ? '#' + CSS.escape(parent.id) : buildSelector(parent);
                return parentSel + ' > ' + tag + ':nth-of-type(' + (sibIdx + 1) + ')';
            }
        }
        // Fallback: use global index with nth-of-type (less specific but valid)
        return tag + ':nth-of-type(' + (idx + 1) + ')';
    }

    const intentScorers = {
        submit_form(el, tag, type, text, role, aria) {
            let score = 0;
            let reasons = [];
            if (type === 'submit') { score += 0.5; reasons.push('type=submit'); }
            if (tag === 'button' && !el.type) { score += 0.2; reasons.push('button no-type'); }
            if (/submit|send|save|confirm|create|register|sign.?up|log.?in|continue|next|apply|ok/i.test(text || el.value || aria)) {
                score += 0.3; reasons.push('submit-like text');
            }
            if (el.closest('form')) { score += 0.15; reasons.push('inside form'); }
            if (role === 'button') { score += 0.05; reasons.push('role=button'); }
            return { score, reasons };
        },
        accept_cookies(el, tag, type, text, role, aria) {
            let score = 0;
            let reasons = [];
            if (/accept|agree|consent|allow|got.?it|ok|i.?understand/i.test(text || aria)) {
                score += 0.3; reasons.push('accept-like text');
            }
            if (/cookie/i.test(text || aria)) {
                score += 0.2; reasons.push('mentions cookies');
            }
            const banner = el.closest('[class*=cookie], [class*=consent], [class*=gdpr], [class*=privacy], [id*=cookie], [id*=consent]');
            if (banner) { score += 0.3; reasons.push('inside cookie/consent banner'); }
            if (tag === 'button' || role === 'button') { score += 0.1; reasons.push('is button'); }
            if (/reject|decline|settings|manage|customize/i.test(text || aria)) {
                score -= 0.3; reasons.push('reject/settings (penalty)');
            }
            return { score, reasons };
        },
        auth_action(el, tag, type, text, role, aria) {
            let score = 0;
            let reasons = [];
            if (/log.?in|sign.?in|sign.?up|register|auth|sso|forgot.?password/i.test(text || aria)) {
                score += 0.4; reasons.push('auth-like text');
            }
            if (type === 'submit' && el.closest('form')) {
                const form = el.closest('form');
                const hasPassword = form.querySelector('input[type=password]');
                if (hasPassword) { score += 0.3; reasons.push('form has password field'); }
            }
            if (tag === 'button' || tag === 'a') { score += 0.1; reasons.push('interactive element'); }
            return { score, reasons };
        },
        next_step(el, tag, type, text, role, aria) {
            let score = 0;
            let reasons = [];
            if (/next|continue|proceed|forward|\u2192|\u203A|>>|step/i.test(text || aria)) {
                score += 0.4; reasons.push('next-like text');
            }
            if (tag === 'button' || role === 'button') { score += 0.15; reasons.push('is button'); }
            if (type === 'submit') { score += 0.1; reasons.push('type=submit'); }
            return { score, reasons };
        },
        pagination_next(el, tag, type, text, role, aria) {
            let score = 0;
            let reasons = [];
            if (/next|\u203A|>>|\u2192|older/i.test(text || aria)) {
                score += 0.4; reasons.push('next-like text');
            }
            if (el.rel === 'next') { score += 0.5; reasons.push('rel=next'); }
            const nav = el.closest('nav, [role=navigation], [class*=paginat], [class*=pager]');
            if (nav) { score += 0.2; reasons.push('inside pagination nav'); }
            if (tag === 'a' || tag === 'button') { score += 0.05; reasons.push('interactive element'); }
            return { score, reasons };
        },
        dismiss(el, tag, type, text, role, aria) {
            let score = 0;
            let reasons = [];
            if (/dismiss|close|cancel|no.?thanks|skip|later|not.?now|got.?it|ok|accept/i.test(text || aria)) {
                score += 0.4; reasons.push('dismiss-like text');
            }
            // Overlay / popup / dialog / modal context
            const overlay = el.closest('[class*=overlay], [class*=popup], [class*=banner], [class*=toast], [class*=notification], dialog, [role=dialog], [role=alertdialog], .modal');
            if (overlay) { score += 0.25; reasons.push('inside overlay/dialog/modal'); }
            if (/close|dismiss/i.test(aria)) { score += 0.15; reasons.push('aria close/dismiss'); }
            if (tag === 'button') { score += 0.1; reasons.push('is button'); }
            return { score, reasons };
        },
        search_field(el, tag, type, text, role, aria) {
            let score = 0;
            let reasons = [];
            if (role === 'search' || role === 'searchbox') { score += 0.5; reasons.push('search role'); }
            if (type === 'search') { score += 0.5; reasons.push('type=search'); }
            if (tag === 'input' && /search/i.test(aria || el.placeholder || el.name || '')) {
                score += 0.4; reasons.push('search in attributes');
            }
            if (tag === 'input' || tag === 'textarea') { score += 0.05; reasons.push('is input'); }
            return { score, reasons };
        },
        generic(el, tag, type, text, role, aria) {
            let score = 0;
            let reasons = [];
            // Score by visibility, size, and prominence
            const rect = el.getBoundingClientRect();
            const area = rect.width * rect.height;
            if (area > 3000) { score += 0.15; reasons.push('large area'); }
            // Background color suggests primary element
            const style = getComputedStyle(el);
            const bg = style.backgroundColor;
            if (bg && bg !== 'rgba(0, 0, 0, 0)' && bg !== 'transparent') {
                score += 0.2; reasons.push('has background color');
            }
            // Interactive elements get a base score
            if (tag === 'button' || tag === 'a' || role === 'button') {
                score += 0.15; reasons.push('interactive element');
            }
            // Position: higher (lower y) gets slight bonus
            if (rect.y < 300) { score += 0.1; reasons.push('visible in viewport top'); }
            return { score, reasons };
        },
    };

    const scorer = intentScorers[intent];
    if (!scorer) throw new Error('unknown intent: ' + intent + '. Valid: ' + Object.keys(intentScorers).join(', '));

    const scored = [];
    for (const el of candidates) {
        if (!isVisible(el)) continue;
        const tag = el.tagName.toLowerCase();
        const type = (el.getAttribute('type') || '').toLowerCase();
        const text = getText(el);
        const role = getRole(el);
        const aria = getAriaLabel(el);
        const { score, reasons } = scorer(el, tag, type, text, role, aria);
        if (score <= 0) continue;
        const rect = el.getBoundingClientRect();
        scored.push({
            score: Math.round(score * 1000) / 1000,
            selector: buildSelector(el),
            tag,
            type: type || null,
            role: role || null,
            name: aria || el.name || null,
            text: (el.textContent || '').trim().substring(0, 80) || null,
            reason: reasons.join(', '),
            bounds: { x: Math.round(rect.x), y: Math.round(rect.y), width: Math.round(rect.width), height: Math.round(rect.height) },
        });
    }

    scored.sort((a, b) => b.score - a.score);
    return {
        intent,
        candidateCount: scored.length,
        candidates: scored.slice(0, 5),
        scope: scopeSel || 'document',
    };
})()`
