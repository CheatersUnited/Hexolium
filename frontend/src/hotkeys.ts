const namedKeys: Record<string, string> = {
  ArrowLeft: "Left",
  ArrowRight: "Right",
  ArrowUp: "Up",
  ArrowDown: "Down",
  PageUp: "Page Up",
  PageDown: "Page Down",
  Home: "Home",
  End: "End",
  Delete: "Delete",
  Space: "Space",
};

function keyName(code: string): string | null {
  if (/^F\d{1,2}$/.test(code)) {
    return code;
  }

  const character = /^(?:Key|Digit)([A-Z0-9])$/.exec(code);
  return character ? character[1] : (namedKeys[code] ?? null);
}

export function hotkeyFromEvent(event: KeyboardEvent): string | null {
  const key = keyName(event.code);
  if (!key) {
    return null;
  }

  const modifiers = [event.ctrlKey && "Ctrl", event.altKey && "Alt", event.shiftKey && "Shift"].filter(Boolean);
  if (modifiers.length === 0 && !/^F\d/.test(key)) {
    return null;
  }

  return [...modifiers, key].join("+");
}
