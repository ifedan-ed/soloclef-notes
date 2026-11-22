/**
 * A JavaScript stack as a Sentry event's frames, so the collector groups
 * reports by where they happened. Reads the two formats browsers write:
 *
 *   V8 (Chrome, Edge):        "    at render (https://site/_next/x.js:1:234)"
 *                             "    at https://site/_next/x.js:1:234"
 *   Gecko and JavaScriptCore: "render@https://site/_next/x.js:1:234"
 *
 * Frames come back oldest first, the order the collector expects (the frame
 * that threw is the last). A line that is neither (the "TypeError: …" head of
 * a V8 stack) is skipped; the stack is cut to MAX_FRAMES, keeping the ones
 * nearest the error.
 */

export interface StackFrame {
	function?: string;
	filename: string;
	lineno?: number;
	colno?: number;
	in_app: boolean;
}

export const MAX_FRAMES = 50;

const V8_LINE = /^\s*at (?:(.+?) \((.*)\)|(.*))$/;
const GECKO_LINE = /^\s*(.*?)@(.*)$/;
const LOCATION = /^(.*?)(?::(\d+))?(?::(\d+))?$/;

function frameOf(line: string): StackFrame | null {
	let fn: string | undefined;
	let location: string | undefined;
	const v8 = V8_LINE.exec(line);
	if (v8) {
		fn = v8[1];
		location = v8[2] ?? v8[3];
	} else {
		const gecko = GECKO_LINE.exec(line);
		if (!gecko) return null;
		fn = gecko[1] || undefined;
		location = gecko[2];
	}
	const [, filename = "", lineno, colno] = LOCATION.exec(location?.trim() ?? "") ?? [];
	// A Gecko line has a line number; without one, an "@" in a message would
	// read as a frame.
	if (!filename || (!v8 && !lineno)) return null;
	return {
		...(fn ? { function: fn.slice(0, 200) } : {}),
		filename: filename.slice(0, 500),
		...(lineno ? { lineno: Number(lineno) } : {}),
		...(colno ? { colno: Number(colno) } : {}),
		// The site's own code, not a browser extension's or the engine's.
		in_app:
			!/^(?:chrome|moz|safari(?:-web)?)-extension:|^native$|^<anonymous>$|^\[native code\]$/.test(
				filename
			),
	};
}

export function stackFrames(stack: string | undefined): StackFrame[] {
	if (!stack) return [];
	const frames: StackFrame[] = [];
	for (const line of stack.split("\n")) {
		const frame = frameOf(line);
		if (frame) frames.push(frame);
		if (frames.length === MAX_FRAMES) break;
	}
	return frames.reverse();
}
