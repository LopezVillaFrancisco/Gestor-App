import { useEffect, useState } from "react";

/** Devuelve `value` recién cuando dejó de cambiar durante `ms` (ej. mientras se tipea). */
export function useDebouncedValue<T>(value: T, ms: number): T {
  const [debounced, setDebounced] = useState(value);
  useEffect(() => {
    const t = setTimeout(() => setDebounced(value), ms);
    return () => clearTimeout(t);
  }, [value, ms]);
  return debounced;
}
