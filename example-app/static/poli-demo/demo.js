// The explorer: it reads the app's manifest (SDK spec §11.5), lists its calls,
// sends them to the app's own routes and shows the code, the result and a log.
// Everything from the manifest or a response goes in through textContent, never
// innerHTML.

const THEME_KEY = 'pp-demo-theme';
const GROUPS = ['Render', 'Documents', 'Identity', 'Errors'];
const DEFAULTS = {
	project: 'getting-started',
	template: 'welcome',
	name: 'SDK Demo',
	shortSide: '',
	format: '',
};
const FIELDS = {
	project: { label: 'Project', type: 'text' },
	template: {
		label: 'Template',
		options: [{ value: 'welcome' }, { value: 'does-not-exist' }],
	},
	name: { label: 'Name', type: 'text' },
	shortSide: { label: 'Short side', type: 'number' },
	format: {
		label: 'Format',
		options: [
			{ value: '', label: 'default (jpeg)' },
			{ value: 'png' },
			{ value: 'jpeg' },
			{ value: 'webp' },
		],
	},
};
const LOCK_PATH =
	'M12 2a5 5 0 0 0-5 5v3H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-8a2 2 0 0 0-2-2h-1V7a5 5 0 0 0-5-5Zm-3 8V7a3 3 0 1 1 6 0v3H9Z';

const SVG_TAGS = new Set(['svg', 'path']);

const state = {
	calls: [],
	selectedId: null,
	documentId: null,
	deleted: false,
	ran: new Set(),
	values: new Map(),
	busy: false,
	pdfUrl: null,
	setup: '',
	tab: 'call',
};

const $ = (id) => document.getElementById(id);

function el(tag, props = {}, ...children) {
	const node = SVG_TAGS.has(tag)
		? document.createElementNS('http://www.w3.org/2000/svg', tag)
		: document.createElement(tag);
	for (const [key, value] of Object.entries(props)) {
		if (key === 'className') node.setAttribute('class', value);
		else if (key === 'text') node.textContent = value;
		else if (value === true) node.setAttribute(key, '');
		else if (value !== false && value != null) node.setAttribute(key, value);
	}
	node.append(...children);
	return node;
}

// Theme

function applyTheme(choice) {
	const root = document.documentElement;
	if (choice === 'light' || choice === 'midnight') root.dataset.theme = choice;
	else root.removeAttribute('data-theme');
	for (const button of document.querySelectorAll('[data-theme-choice]')) {
		const pressed = button.dataset.themeChoice === (root.dataset.theme ?? 'auto');
		button.setAttribute('aria-pressed', String(pressed));
	}
}

// Storage can throw (private mode, blocked site data): the theme still applies, it is just not kept.
function keepTheme(choice) {
	try {
		if (choice === 'auto') localStorage.removeItem(THEME_KEY);
		else localStorage.setItem(THEME_KEY, choice);
	} catch {
		// not kept
	}
}

function keptTheme() {
	try {
		return localStorage.getItem(THEME_KEY);
	} catch {
		return null;
	}
}

function startTheme() {
	applyTheme(keptTheme());
	for (const button of document.querySelectorAll('[data-theme-choice]')) {
		button.addEventListener('click', () => {
			const choice = button.dataset.themeChoice;
			keepTheme(choice);
			applyTheme(choice);
		});
	}
}

// Calls

const selectedCall = () => state.calls.find((call) => call.id === state.selectedId);

function valuesOf(call) {
	if (!state.values.has(call.id)) {
		state.values.set(
			call.id,
			Object.fromEntries(call.fields.map((name) => [name, DEFAULTS[name]]))
		);
	}
	return state.values.get(call.id);
}

function lockOf(call) {
	if (!call.needsDocument || state.documentId) return null;
	return state.deleted ? 'Its document was deleted' : 'Needs a stored document';
}

function requestUrl(call) {
	const values = valuesOf(call);
	const query = new URLSearchParams();
	for (const name of call.fields) {
		if (values[name] !== '') query.set(name, values[name]);
	}
	const route = state.documentId
		? call.route.replace('{id}', encodeURIComponent(state.documentId))
		: call.route;
	const search = query.toString();
	return search ? `${route}?${search}` : route;
}

// One tokenizer for every language of the snippets: a string, a comment, a word (a
// keyword or not, so digits inside a name stay out of the numbers) or a number. A `#`
// opens a comment only at the start of a line or after a space, so `a#b` and a `#` or
// `//` inside a string stay code.
const KEYWORDS = new Set(
	(
		'abstract as async await break case catch class const continue def defer do else elif end ' +
		'enum export extends false final finally fn for from func function go if impl import in ' +
		'interface lambda let match mod mut namespace new nil null package private protected ' +
		'pub public raise range return self static struct super switch this throw true try type ' +
		'undefined use using var void while with yield None True False'
	).split(' ')
);
const CODE_TOKEN =
	/(?<comment>\/\/[^\n]*|\/\*[\s\S]*?\*\/|(?<=^|\s)#[^\n]*)|(?<string>'(?:\\.|[^'\\\n])*'|"(?:\\.|[^"\\\n])*"|`[^`]*`)|(?<word>[A-Za-z_$][\w$]*)|(?<number>\d+(?:\.\d+)?)/gm;

function tokenKind({ comment, string, word, number }) {
	if (comment) return 'comment';
	if (string) return 'string';
	if (number) return 'number';
	return KEYWORDS.has(word) ? 'keyword' : null;
}

function highlightCode(text) {
	const fragment = document.createDocumentFragment();
	let last = 0;
	for (const match of text.matchAll(CODE_TOKEN)) {
		const kind = tokenKind(match.groups);
		if (!kind) continue;
		fragment.append(
			text.slice(last, match.index),
			el('span', { className: `tok-${kind}`, text: match[0] })
		);
		last = match.index + match[0].length;
	}
	fragment.append(text.slice(last));
	return fragment;
}

function copyButton(code) {
	const button = el('button', {
		type: 'button',
		className: 'code-copy',
		'data-copy': true,
		text: 'Copy',
	});
	let reset;
	button.addEventListener('click', async () => {
		try {
			await navigator.clipboard.writeText(code);
		} catch {
			return;
		}
		button.textContent = 'Copied';
		clearTimeout(reset);
		reset = setTimeout(() => {
			button.textContent = 'Copy';
		}, 1500);
	});
	return button;
}

// The tabs follow the ARIA tabs pattern: one tab in the tab order, the arrow keys move and select.
function codeTabs(tabs) {
	const list = el('div', { role: 'tablist' });
	for (const [index, name] of tabs.entries()) {
		const selected = name === state.tab;
		const tab = el('button', {
			type: 'button',
			role: 'tab',
			id: `code-tab-${name}`,
			'aria-controls': 'code-panel',
			className: 'code-tab',
			'aria-selected': String(selected),
			tabindex: selected ? '0' : '-1',
			text: name === 'call' ? 'call' : 'client setup',
		});
		// Rebuilding the bar removes the button that had focus: put it back on the new one.
		tab.addEventListener('click', () => chooseTab(name, true));
		tab.addEventListener('keydown', (event) => {
			const step = { ArrowRight: 1, ArrowLeft: -1 }[event.key];
			if (!step) return;
			event.preventDefault();
			chooseTab(tabs[(index + step + tabs.length) % tabs.length], true);
		});
		list.append(tab);
	}
	return list;
}

function chooseTab(name, focus = false) {
	state.tab = name;
	renderCode();
	if (focus) document.querySelector('#code [role="tab"][aria-selected="true"]').focus();
}

function renderCode() {
	const call = selectedCall();
	const root = $('code');
	root.replaceChildren();
	if (!call) return;
	const tabs = state.setup ? ['call', 'setup'] : ['call'];
	if (!tabs.includes(state.tab)) state.tab = 'call';
	const code = state.tab === 'setup' ? state.setup : call.code;
	root.append(
		el(
			'div',
			{ className: 'code-block' },
			el(
				'div',
				{ className: 'code-bar' },
				codeTabs(tabs),
				...(navigator.clipboard ? [copyButton(code)] : [])
			),
			el(
				'pre',
				{
					className: 'code',
					id: 'code-panel',
					role: 'tabpanel',
					'aria-labelledby': `code-tab-${state.tab}`,
					tabindex: '0',
				},
				highlightCode(code)
			)
		),
		el('div', { className: 'request', text: `${call.method} ${requestUrl(call)}` })
	);
}

function fieldControl(call, name) {
	const spec = FIELDS[name];
	const values = valuesOf(call);
	const control = spec.options
		? el(
				'select',
				{},
				...spec.options.map((option) =>
					el('option', { value: option.value, text: option.label ?? option.value })
				)
			)
		: el('input', { type: spec.type, ...(spec.type === 'number' ? { min: '1' } : {}) });
	control.name = name;
	control.value = values[name];
	control.addEventListener('input', () => {
		values[name] = control.value;
		renderCode();
	});
	return el('label', { className: 'field', text: spec.label }, control);
}

function callRow(call) {
	const lock = lockOf(call);
	const selected = call.id === state.selectedId;
	const sub = lock
		? el(
				'span',
				{ className: 'call-method' },
				el(
					'svg',
					{ className: 'lock', viewBox: '0 0 24 24', 'aria-hidden': 'true' },
					el('path', { d: LOCK_PATH })
				),
				lock
			)
		: el('span', { className: 'call-method', text: call.call });
	const head = el(
		'button',
		{ type: 'button', className: 'call-select', disabled: Boolean(lock) },
		el('span', { className: 'call-label', text: call.label }),
		el('br'),
		sub
	);
	head.addEventListener('click', () => select(call.id));
	const row = el('div', {
		className: 'call',
		'data-call': call.id,
		'aria-current': selected ? 'true' : null,
		'aria-disabled': lock ? 'true' : null,
	});
	row.append(head);
	if (selected) {
		const run = el('button', {
			type: 'button',
			className: 'btn btn-primary',
			'data-run': '',
			disabled: Boolean(lock) || state.busy,
			text: `Run ${call.call}`,
		});
		run.addEventListener('click', () => runOne(call));
		const all = el('button', {
			type: 'button',
			className: 'btn btn-ghost',
			'data-run-all': '',
			disabled: state.busy,
			text: 'Run all',
		});
		all.addEventListener('click', runAll);
		row.append(
			...call.fields.map((name) => fieldControl(call, name)),
			el('div', { className: 'actions' }, run, all)
		);
	}
	return row;
}

function renderCalls() {
	const root = $('calls');
	root.replaceChildren();
	for (const group of GROUPS) {
		const calls = state.calls.filter((call) => call.group === group);
		if (calls.length === 0) continue;
		const ran = calls.filter((call) => state.ran.has(call.id)).length;
		root.append(
			el(
				'div',
				{ className: 'group-title' },
				el('span', { text: group }),
				el('span', { text: `${ran} of ${calls.length} run` })
			),
			...calls.map(callRow)
		);
	}
}

function select(id) {
	const call = state.calls.find((candidate) => candidate.id === id);
	if (!call || lockOf(call)) return;
	state.selectedId = id;
	renderCalls();
	renderCode();
}

// Results

function highlight(value) {
	const fragment = document.createDocumentFragment();
	const text = JSON.stringify(value, null, 2);
	const token =
		/("(?:\\.|[^"\\])*")(\s*:)?|\b(?:true|false|null)\b|-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?/g;
	let last = 0;
	for (const match of text.matchAll(token)) {
		fragment.append(text.slice(last, match.index));
		const kind = match[1]
			? match[2]
				? 'key'
				: 'string'
			: /^(true|false|null)$/.test(match[0])
				? 'literal'
				: 'number';
		if (kind === 'key') {
			fragment.append(el('span', { className: 'json-key', text: match[1] }), match[2]);
		} else {
			fragment.append(el('span', { className: `json-${kind}`, text: match[0] }));
		}
		last = match.index + match[0].length;
	}
	fragment.append(text.slice(last));
	return fragment;
}

function thumbnailsOf(body) {
	const list = Array.isArray(body) ? body : body?.thumbnails;
	return Array.isArray(list) &&
		list.length > 0 &&
		list.every((item) => typeof item?.data === 'string')
		? list
		: null;
}

function outputOf(kind, payload) {
	if (kind === 'pdf') {
		return el('iframe', { src: payload, title: 'PDF result' });
	}
	if (kind === 'thumbnails') {
		return payload.map((thumbnail) =>
			el('img', {
				src: `data:${thumbnail.contentType ?? 'image/png'};base64,${thumbnail.data}`,
				alt: `Page ${thumbnail.page ?? ''}`.trim(),
				width: thumbnail.width,
				height: thumbnail.height,
			})
		);
	}
	if (kind === 'deleted') return el('p', { text: 'Deleted' });
	if (kind === 'error') return el('pre', { className: 'error-payload' }, highlight(payload));
	if (kind === 'error-text') return el('pre', { className: 'error-payload', text: payload });
	if (kind === 'text') return el('pre', { className: 'json', text: payload });
	return el('pre', { className: 'json' }, highlight(payload));
}

function showResult({ status, kind, payload, ms, size }) {
	const ok = typeof status === 'number' && status < 400;
	const requestId = payload?.requestId;
	const output = outputOf(kind, payload);
	$('result').replaceChildren(
		el('span', {
			className: `badge ${ok ? 'badge-success' : 'badge-danger'}`,
			text: String(status ?? 'Failed'),
		}),
		el('div', { className: 'output' }, ...[output].flat()),
		el(
			'div',
			{ className: 'bar' },
			el('span', { text: `${ms} ms` }),
			...(requestId ? [el('span', { text: `requestId ${requestId}` })] : []),
			el('span', { text: `${size} bytes` })
		)
	);
}

function logRun(call, url, status, ms, requestId) {
	const line = `${call.method} ${url} → ${status} in ${ms} ms${requestId ? ` (requestId ${requestId})` : ''}`;
	let list = $('log').querySelector('.log');
	if (!list) {
		list = el('ul', { className: 'log' });
		$('log').append(list);
	}
	list.prepend(el('li', { text: line }));
}

async function readResponse(response) {
	const type = response.headers.get('content-type') ?? '';
	const bytes = await response.arrayBuffer();
	const size = bytes.byteLength;
	if (response.status === 204) return { kind: 'deleted', size };
	if (response.status < 400 && type.includes('application/pdf')) {
		if (state.pdfUrl) URL.revokeObjectURL(state.pdfUrl);
		state.pdfUrl = URL.createObjectURL(new Blob([bytes], { type: 'application/pdf' }));
		return { kind: 'pdf', payload: state.pdfUrl, size };
	}
	const text = new TextDecoder().decode(bytes);
	let body;
	try {
		body = JSON.parse(text);
	} catch {
		return { kind: response.status >= 400 ? 'error-text' : 'text', payload: text, size };
	}
	if (response.status >= 400) return { kind: 'error', payload: body, size };
	const thumbnails = thumbnailsOf(body);
	return thumbnails
		? { kind: 'thumbnails', payload: thumbnails, size }
		: { kind: 'json', payload: body, size };
}

async function runCall(call) {
	const url = requestUrl(call);
	const started = performance.now();
	let status;
	let result;
	try {
		const response = await fetch(url, { method: call.method });
		status = response.status;
		result = await readResponse(response);
	} catch (error) {
		result = {
			kind: 'error',
			payload: { message: error instanceof Error ? error.message : String(error) },
			size: 0,
		};
	}
	const ms = Math.round(performance.now() - started);
	showResult({ status, ms, ...result });
	logRun(call, url, status ?? 'failed', ms, result.payload?.requestId);
	// A call that got an answer counts as run, a 404 included: the Errors call is meant to fail.
	if (status !== undefined) state.ran.add(call.id);
	if (status !== undefined && status < 400) {
		if (call.storesDocument && typeof result.payload?.id === 'string') {
			state.documentId = result.payload.id;
			state.deleted = false;
		}
		if (call.deletesDocument) {
			state.documentId = null;
			state.deleted = true;
		}
	}
	renderCalls();
	renderCode();
}

// One run at a time: a second click while a call is in flight would send it twice.
async function runOne(call) {
	if (state.busy) return;
	state.busy = true;
	renderCalls();
	try {
		await runCall(call);
	} finally {
		state.busy = false;
		renderCalls();
	}
}

// Stored documents come first, so the calls that need one can run.
function runOrder() {
	const stores = state.calls.filter((call) => call.storesDocument);
	const rest = state.calls.filter((call) => !call.storesDocument);
	const firstNeeding = rest.findIndex((call) => call.needsDocument);
	const at = firstNeeding === -1 ? rest.length : firstNeeding;
	return [...rest.slice(0, at), ...stores, ...rest.slice(at)];
}

async function runAll() {
	if (state.busy) return;
	state.busy = true;
	renderCalls();
	try {
		for (const call of runOrder()) {
			if (!lockOf(call)) await runCall(call);
		}
	} finally {
		state.busy = false;
		renderCalls();
	}
}

async function start() {
	startTheme();
	let manifest;
	try {
		const response = await fetch('/demo-manifest.json');
		if (!response.ok) throw new Error(`${response.status}`);
		manifest = await response.json();
	} catch (error) {
		$('calls').replaceChildren(
			el('p', { text: `Could not load /demo-manifest.json (${error.message}).` })
		);
		return;
	}
	$('title').textContent = `${manifest.framework} demo`;
	$('package').textContent = `${manifest.package} ${manifest.version}`;
	$('docs').setAttribute('href', manifest.docs);
	state.calls = manifest.calls;
	state.setup = typeof manifest.setup === 'string' ? manifest.setup : '';
	state.selectedId = manifest.calls[0]?.id ?? null;
	renderCalls();
	renderCode();
}

start();
