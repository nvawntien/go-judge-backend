'use client';

import {
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent as ReactKeyboardEvent,
  type ReactNode,
} from 'react';
import { createPortal } from 'react-dom';
import { API_BASE_URL } from '@/lib/api';
import { avatarUrl, initials } from '@/lib/format';
import styles from './primitives.module.css';

/* ----------------------------------------------------- floating positioning */

interface FloatingCoords {
  top: number;
  left: number;
  minWidth: number;
}

function computeFloatingPosition(
  anchor: HTMLElement,
  preferredMinWidth = 184,
  estimatedHeight = 240,
  align: 'start' | 'end' = 'start',
): FloatingCoords {
  const rect = anchor.getBoundingClientRect();
  const vw = typeof window !== 'undefined' ? window.innerWidth : 1280;
  const vh = typeof window !== 'undefined' ? window.innerHeight : 800;
  const minWidth = Math.min(Math.max(rect.width, preferredMinWidth), vw - 24);
  const spaceBelow = vh - rect.bottom - 12;
  const flipUp = spaceBelow < Math.min(estimatedHeight, 200) && rect.top > spaceBelow;
  const top = flipUp ? Math.max(12, rect.top - Math.min(estimatedHeight, rect.top - 12)) : rect.bottom + 6;
  const rawLeft = align === 'end' ? rect.right - minWidth : rect.left;
  const left = Math.max(12, Math.min(rawLeft, vw - minWidth - 12));
  return { top, left, minWidth };
}

const useIsoLayoutEffect = typeof window !== 'undefined' ? useLayoutEffect : useEffect;

/* ----------------------------------------------------------- Custom Select */

export interface SelectOption<T extends string = string> {
  value: T;
  label: string;
  description?: string;
  icon?: ReactNode;
  disabled?: boolean;
}

export interface SelectProps<T extends string = string> {
  id?: string;
  name?: string;
  value: T;
  options: readonly SelectOption<T>[];
  onChange: (value: T) => void;
  prefix?: string;
  placeholder?: string;
  ariaLabel?: string;
  ariaLabelledBy?: string;
  disabled?: boolean;
  size?: 'sm' | 'md';
  minMenuWidth?: number;
  align?: 'start' | 'end';
  className?: string;
  style?: CSSProperties;
}

export function Select<T extends string = string>({
  id,
  name,
  value,
  options,
  onChange,
  prefix,
  placeholder = 'Select…',
  ariaLabel,
  ariaLabelledBy,
  disabled = false,
  size = 'md',
  minMenuWidth = 196,
  align = 'start',
  className,
  style,
}: SelectProps<T>) {
  const generatedId = useId();
  const buttonId = id ?? `ac-select-${generatedId}`;
  const listboxId = `ac-listbox-${generatedId}`;
  const triggerRef = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const [activeIndex, setActiveIndex] = useState(0);
  const [coords, setCoords] = useState<FloatingCoords | null>(null);
  const typeaheadRef = useRef<{ buffer: string; lastAt: number }>({ buffer: '', lastAt: 0 });

  const selectedIndex = useMemo(
    () => options.findIndex((opt) => opt.value === value),
    [options, value],
  );
  const selected = selectedIndex >= 0 ? options[selectedIndex] : undefined;

  const updatePosition = useCallback(() => {
    if (!triggerRef.current) return;
    const estHeight = Math.min(320, options.length * 36 + 12);
    setCoords(computeFloatingPosition(triggerRef.current, minMenuWidth, estHeight, align));
  }, [align, minMenuWidth, options.length]);

  const closeMenu = useCallback((restoreFocus = false) => {
    setOpen(false);
    if (restoreFocus) {
      triggerRef.current?.focus();
    }
  }, []);

  const openMenu = useCallback(
    (initialIdx?: number) => {
      if (disabled || options.length === 0) return;
      const firstEnabled = options.findIndex((o) => !o.disabled);
      const target =
        initialIdx !== undefined && initialIdx >= 0 && !options[initialIdx]?.disabled
          ? initialIdx
          : selectedIndex >= 0 && !options[selectedIndex]?.disabled
            ? selectedIndex
            : Math.max(0, firstEnabled);
      setActiveIndex(target);
      updatePosition();
      setOpen(true);
    },
    [disabled, options, selectedIndex, updatePosition],
  );

  useIsoLayoutEffect(() => {
    if (!open) return;
    updatePosition();
    const onScrollOrResize = () => updatePosition();
    window.addEventListener('resize', onScrollOrResize);
    window.addEventListener('scroll', onScrollOrResize, true);
    return () => {
      window.removeEventListener('resize', onScrollOrResize);
      window.removeEventListener('scroll', onScrollOrResize, true);
    };
  }, [open, updatePosition]);

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (event: MouseEvent) => {
      const target = event.target as Node | null;
      if (!target) return;
      if (triggerRef.current?.contains(target) || menuRef.current?.contains(target)) return;
      setOpen(false);
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        event.stopPropagation();
        closeMenu(true);
      }
    };
    document.addEventListener('mousedown', onPointerDown);
    document.addEventListener('keydown', onKeyDown, true);
    return () => {
      document.removeEventListener('mousedown', onPointerDown);
      document.removeEventListener('keydown', onKeyDown, true);
    };
  }, [closeMenu, open]);

  useEffect(() => {
    if (!open || !menuRef.current) return;
    const activeEl = menuRef.current.querySelector<HTMLElement>(`[data-opt-idx="${activeIndex}"]`);
    activeEl?.scrollIntoView?.({ block: 'nearest' });
  }, [activeIndex, open]);

  const stepActive = (delta: 1 | -1) => {
    if (options.length === 0) return;
    let idx = activeIndex;
    for (let count = 0; count < options.length; count += 1) {
      idx = (idx + delta + options.length) % options.length;
      if (!options[idx]?.disabled) {
        setActiveIndex(idx);
        return;
      }
    }
  };

  const commitOption = (idx: number) => {
    const opt = options[idx];
    if (!opt || opt.disabled) return;
    onChange(opt.value);
    closeMenu(true);
  };

  const handleKeyDown = (event: ReactKeyboardEvent<HTMLButtonElement>) => {
    if (disabled) return;
    if (!open) {
      if (event.key === 'ArrowDown' || event.key === 'Enter' || event.key === ' ') {
        event.preventDefault();
        openMenu();
      } else if (event.key === 'ArrowUp') {
        event.preventDefault();
        for (let i = options.length - 1; i >= 0; i -= 1) {
          if (!options[i]?.disabled) {
            openMenu(i);
            break;
          }
        }
      }
      return;
    }

    switch (event.key) {
      case 'ArrowDown':
        event.preventDefault();
        stepActive(1);
        break;
      case 'ArrowUp':
        event.preventDefault();
        stepActive(-1);
        break;
      case 'Home': {
        event.preventDefault();
        const first = options.findIndex((o) => !o.disabled);
        if (first >= 0) setActiveIndex(first);
        break;
      }
      case 'End': {
        event.preventDefault();
        for (let i = options.length - 1; i >= 0; i -= 1) {
          if (!options[i]?.disabled) {
            setActiveIndex(i);
            break;
          }
        }
        break;
      }
      case 'Enter':
      case ' ':
        event.preventDefault();
        commitOption(activeIndex);
        break;
      case 'Tab':
        setOpen(false);
        break;
      default:
        if (event.key.length === 1 && !event.ctrlKey && !event.metaKey && !event.altKey) {
          const now = Date.now();
          const buffer =
            now - typeaheadRef.current.lastAt < 500
              ? typeaheadRef.current.buffer + event.key.toLowerCase()
              : event.key.toLowerCase();
          typeaheadRef.current = { buffer, lastAt: now };
          const matchIdx = options.findIndex(
            (o) => !o.disabled && o.label.toLowerCase().startsWith(buffer),
          );
          if (matchIdx >= 0) setActiveIndex(matchIdx);
        }
        break;
    }
  };

  return (
    <div className={`${styles.selectRoot}${className ? ` ${className}` : ''}`} style={style}>
      {name && <input type="hidden" name={name} value={value} disabled={disabled} />}
      <button
        id={buttonId}
        ref={triggerRef}
        type="button"
        disabled={disabled}
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={open ? listboxId : undefined}
        aria-label={ariaLabel}
        aria-labelledby={ariaLabelledBy}
        onClick={() => (open ? closeMenu(false) : openMenu())}
        onKeyDown={handleKeyDown}
        className={`${styles.selectTrigger}${size === 'sm' ? ` ${styles.selectTriggerSm}` : ''}`}
      >
        <span className={styles.selectValue}>
          {selected?.icon && <span className={styles.selectIcon}>{selected.icon}</span>}
          {prefix && <span className={styles.selectPrefix}>{prefix}:</span>}
          <span className={styles.selectLabelText}>{selected ? selected.label : placeholder}</span>
        </span>
        <span className={styles.selectChevron} aria-hidden="true">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.3" strokeLinecap="round" strokeLinejoin="round">
            <path d="m6 9 6 6 6-6" />
          </svg>
        </span>
      </button>

      {open &&
        typeof document !== 'undefined' &&
        createPortal(
          <div
            id={listboxId}
            ref={menuRef}
            role="listbox"
            aria-label={ariaLabel ?? prefix ?? 'Options'}
            aria-labelledby={ariaLabel ? undefined : ariaLabelledBy}
            aria-activedescendant={`${listboxId}-opt-${activeIndex}`}
            className={styles.floatingMenu}
            style={
              coords
                ? { top: coords.top, left: coords.left, minWidth: coords.minWidth }
                : { top: 0, left: 0, minWidth: minMenuWidth }
            }
          >
            {options.map((opt, idx) => {
              const isSelected = opt.value === value;
              const isActive = idx === activeIndex;
              return (
                <button
                  key={`${opt.value}-${idx}`}
                  id={`${listboxId}-opt-${idx}`}
                  data-opt-idx={idx}
                  data-value={opt.value}
                  type="button"
                  role="option"
                  disabled={opt.disabled}
                  aria-selected={isSelected}
                  onMouseEnter={() => !opt.disabled && setActiveIndex(idx)}
                  onMouseDown={(event) => event.preventDefault()}
                  onClick={() => commitOption(idx)}
                  className={[
                    styles.optionItem,
                    isActive ? styles.optionItemActive : '',
                    isSelected ? styles.optionItemSelected : '',
                    opt.disabled ? styles.optionItemDisabled : '',
                  ]
                    .filter(Boolean)
                    .join(' ')}
                >
                  <span className={styles.optionMain}>
                    {opt.icon && <span className={styles.selectIcon}>{opt.icon}</span>}
                    <span className={styles.optionTextGroup}>
                      <span>{opt.label}</span>
                      {opt.description && <span className={styles.optionDesc}>{opt.description}</span>}
                    </span>
                  </span>
                  {isSelected && (
                    <span className={styles.optionCheck} aria-hidden="true">
                      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round">
                        <path d="M20 6 9 17l-5-5" />
                      </svg>
                    </span>
                  )}
                </button>
              );
            })}
          </div>,
          document.body,
        )}
    </div>
  );
}

/* ----------------------------------------------------------- Track Selector */

export type TrackFilterValue = '' | 'dsa' | 'beyond-leetcode' | 'system-design';

function TrackGlyph({ kind }: { kind: 'all' | 'dsa' | 'beyond' | 'design' }) {
  const common = {
    width: 14,
    height: 14,
    viewBox: '0 0 24 24',
    fill: 'none',
    stroke: 'currentColor',
    strokeWidth: 1.85,
    strokeLinecap: 'round' as const,
    strokeLinejoin: 'round' as const,
    'aria-hidden': true,
  };
  if (kind === 'dsa') {
    return (
      <svg {...common}>
        <path d="m16 18 6-6-6-6" />
        <path d="m8 6-6 6 6 6" />
      </svg>
    );
  }
  if (kind === 'beyond') {
    return (
      <svg {...common}>
        <path d="M6 3h12l4 6-10 13L2 9Z" />
        <path d="M2 9h20" />
      </svg>
    );
  }
  if (kind === 'design') {
    return (
      <svg {...common}>
        <rect x="3" y="3" width="7" height="7" rx="1.5" />
        <rect x="14" y="3" width="7" height="7" rx="1.5" />
        <rect x="8.5" y="14" width="7" height="7" rx="1.5" />
        <path d="M6.5 10v2.5h11V10M12 12.5V14" />
      </svg>
    );
  }
  return (
    <svg {...common}>
      <path d="m12 2 9 4.5-9 4.5-9-4.5L12 2Z" />
      <path d="m3 12 9 4.5 9-4.5" />
      <path d="m3 17 9 4.5 9-4.5" />
    </svg>
  );
}

export function formatTrackLabel(track: string | null | undefined): string {
  if (!track) return 'All tracks';
  if (track === 'dsa') return 'Algorithms & DSA';
  if (track === 'beyond-leetcode' || track === 'beyond_leetcode') return 'Beyond LeetCode';
  if (track === 'system-design' || track === 'system_design') return 'System Design';
  return track;
}

export function TrackSelect<T extends string = TrackFilterValue>({
  id,
  value,
  onChange,
  includeAll = true,
  includeSystemDesign = false,
  includeBeyond = true,
  beyondDisabledReason,
  prefix,
  ariaLabel = 'Track',
  disabled = false,
  size = 'md',
  style,
}: {
  id?: string;
  value: T;
  onChange: (value: T) => void;
  includeAll?: boolean;
  includeSystemDesign?: boolean;
  includeBeyond?: boolean;
  beyondDisabledReason?: string;
  prefix?: string;
  ariaLabel?: string;
  disabled?: boolean;
  size?: 'sm' | 'md';
  style?: CSSProperties;
}) {
  const options = useMemo(() => {
    const list: SelectOption<T>[] = [];
    if (includeAll) {
      list.push({
        value: '' as T,
        label: 'All tracks',
        description: 'Every published engineering track',
        icon: <TrackGlyph kind="all" />,
      });
    }
    list.push({
      value: 'dsa' as T,
      label: 'Algorithms & DSA',
      description: 'Core data structures and algorithmic problem solving',
      icon: <TrackGlyph kind="dsa" />,
    });
    if (includeBeyond) {
      list.push({
        value: 'beyond-leetcode' as T,
        label: 'Beyond LeetCode',
        description: beyondDisabledReason ?? 'Production systems, concurrency and interview craft',
        icon: <TrackGlyph kind="beyond" />,
        disabled: Boolean(beyondDisabledReason),
      });
    }
    if (includeSystemDesign) {
      list.push({
        value: 'system-design' as T,
        label: 'System Design',
        description: 'Distributed architecture studio and human review',
        icon: <TrackGlyph kind="design" />,
      });
    }
    return list;
  }, [beyondDisabledReason, includeAll, includeBeyond, includeSystemDesign]);

  return (
    <Select<T>
      id={id}
      value={value}
      options={options}
      onChange={onChange}
      prefix={prefix}
      ariaLabel={ariaLabel}
      disabled={disabled}
      size={size}
      minMenuWidth={248}
      style={style}
    />
  );
}

/* ------------------------------------------------------------- Action Menu */

export interface ActionMenuItem {
  key: string;
  label: string;
  icon?: ReactNode;
  tone?: 'default' | 'danger';
  disabled?: boolean;
  dividerBefore?: boolean;
  onSelect: () => void;
}

export function ActionMenu({
  label = 'More actions',
  ariaLabel,
  items,
  triggerContent,
  align = 'end',
}: {
  label?: string;
  ariaLabel?: string;
  items: readonly ActionMenuItem[];
  triggerContent?: ReactNode;
  align?: 'start' | 'end';
}) {
  const effectiveLabel = ariaLabel ?? label;
  const id = useId();
  const menuId = `ac-action-menu-${id}`;
  const triggerRef = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const [activeIndex, setActiveIndex] = useState(0);
  const [coords, setCoords] = useState<FloatingCoords | null>(null);

  const closeMenu = useCallback((restoreFocus = false) => {
    setOpen(false);
    if (restoreFocus) triggerRef.current?.focus();
  }, []);

  const updatePosition = useCallback(() => {
    if (!triggerRef.current) return;
    setCoords(computeFloatingPosition(triggerRef.current, 176, items.length * 36 + 16, align));
  }, [align, items.length]);

  const openMenu = () => {
    const first = items.findIndex((item) => !item.disabled);
    setActiveIndex(Math.max(0, first));
    updatePosition();
    setOpen(true);
  };

  useIsoLayoutEffect(() => {
    if (!open) return;
    updatePosition();
    window.addEventListener('resize', updatePosition);
    window.addEventListener('scroll', updatePosition, true);
    return () => {
      window.removeEventListener('resize', updatePosition);
      window.removeEventListener('scroll', updatePosition, true);
    };
  }, [open, updatePosition]);

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (event: MouseEvent) => {
      const target = event.target as Node | null;
      if (!target) return;
      if (triggerRef.current?.contains(target) || menuRef.current?.contains(target)) return;
      setOpen(false);
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        closeMenu(true);
      }
    };
    document.addEventListener('mousedown', onPointerDown);
    document.addEventListener('keydown', onKeyDown, true);
    return () => {
      document.removeEventListener('mousedown', onPointerDown);
      document.removeEventListener('keydown', onKeyDown, true);
    };
  }, [closeMenu, open]);

  useEffect(() => {
    if (!open || !menuRef.current) return;
    const btn = menuRef.current.querySelector<HTMLButtonElement>(`[data-menu-idx="${activeIndex}"]`);
    btn?.focus();
  }, [activeIndex, open]);

  const step = (delta: 1 | -1) => {
    let idx = activeIndex;
    for (let i = 0; i < items.length; i += 1) {
      idx = (idx + delta + items.length) % items.length;
      if (!items[idx]?.disabled) {
        setActiveIndex(idx);
        return;
      }
    }
  };

  return (
    <>
      <button
        ref={triggerRef}
        type="button"
        aria-label={effectiveLabel}
        title={effectiveLabel}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? menuId : undefined}
        onClick={() => (open ? closeMenu(false) : openMenu())}
        onKeyDown={(event) => {
          if (!open && (event.key === 'ArrowDown' || event.key === 'Enter' || event.key === ' ')) {
            event.preventDefault();
            openMenu();
          }
        }}
        className={triggerContent ? 'ac-button ac-button-secondary ac-button-sm' : styles.menuTriggerIcon}
      >
        {triggerContent ?? (
          <svg width="15" height="15" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
            <circle cx="5" cy="12" r="1.8" />
            <circle cx="12" cy="12" r="1.8" />
            <circle cx="19" cy="12" r="1.8" />
          </svg>
        )}
      </button>
      {open &&
        typeof document !== 'undefined' &&
        createPortal(
          <div
            id={menuId}
            ref={menuRef}
            role="menu"
            aria-label={effectiveLabel}
            className={styles.floatingMenu}
            style={
              coords
                ? { top: coords.top, left: coords.left, minWidth: coords.minWidth }
                : { top: 0, left: 0, minWidth: 176 }
            }
            onKeyDown={(event) => {
              if (event.key === 'ArrowDown') {
                event.preventDefault();
                step(1);
              } else if (event.key === 'ArrowUp') {
                event.preventDefault();
                step(-1);
              } else if (event.key === 'Home') {
                event.preventDefault();
                const first = items.findIndex((i) => !i.disabled);
                if (first >= 0) setActiveIndex(first);
              } else if (event.key === 'End') {
                event.preventDefault();
                for (let i = items.length - 1; i >= 0; i -= 1) {
                  if (!items[i]?.disabled) {
                    setActiveIndex(i);
                    break;
                  }
                }
              } else if (event.key === 'Tab') {
                setOpen(false);
              }
            }}
          >
            {items.map((item, idx) => (
              <div key={item.key}>
                {item.dividerBefore && <div className={styles.menuDivider} role="separator" />}
                <button
                  type="button"
                  role="menuitem"
                  data-menu-idx={idx}
                  disabled={item.disabled}
                  onMouseEnter={() => !item.disabled && setActiveIndex(idx)}
                  onClick={() => {
                    if (item.disabled) return;
                    setOpen(false);
                    item.onSelect();
                  }}
                  className={[
                    styles.optionItem,
                    idx === activeIndex ? styles.optionItemActive : '',
                    item.tone === 'danger' ? styles.menuItemDanger : '',
                    item.disabled ? styles.optionItemDisabled : '',
                  ]
                    .filter(Boolean)
                    .join(' ')}
                >
                  <span className={styles.optionMain}>
                    {item.icon && <span className={styles.selectIcon}>{item.icon}</span>}
                    <span>{item.label}</span>
                  </span>
                </button>
              </div>
            ))}
          </div>,
          document.body,
        )}
    </>
  );
}

/* ------------------------------------------- Filter Toolbar & Search Input */

export function SearchInput({
  id,
  value,
  onChange,
  onClear,
  placeholder = 'Search…',
  ariaLabel = 'Search',
  disabled = false,
  style,
}: {
  id?: string;
  value: string;
  onChange: (value: string) => void;
  onClear?: () => void;
  placeholder?: string;
  ariaLabel?: string;
  disabled?: boolean;
  style?: CSSProperties;
}) {
  return (
    <div className={styles.searchWrap} style={style}>
      <span className={styles.searchIcon} aria-hidden="true">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
          <circle cx="11" cy="11" r="7" />
          <path d="m20 20-3.4-3.4" />
        </svg>
      </span>
      <input
        id={id}
        type="search"
        value={value}
        disabled={disabled}
        aria-label={ariaLabel}
        placeholder={placeholder}
        onChange={(event) => onChange(event.target.value)}
        className={styles.searchInput}
      />
      {value && !disabled && (
        <button
          type="button"
          aria-label="Clear search"
          onClick={() => (onClear ? onClear() : onChange(''))}
          className={styles.searchClear}
        >
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round">
            <path d="M18 6 6 18M6 6l12 12" />
          </svg>
        </button>
      )}
    </div>
  );
}

export function FilterToolbar({
  children,
  trailing,
  flush = false,
  ariaLabel = 'Filters',
  style,
}: {
  children: ReactNode;
  trailing?: ReactNode;
  flush?: boolean;
  ariaLabel?: string;
  style?: CSSProperties;
}) {
  return (
    <div
      role="region"
      aria-label={ariaLabel}
      className={`${styles.filterToolbar}${flush ? ` ${styles.filterToolbarFlush}` : ''}`}
      style={style}
    >
      <div className={styles.filterPrimary}>{children}</div>
      {trailing && <div className={styles.filterSecondary}>{trailing}</div>}
    </div>
  );
}

/* ------------------------------------------------------- Segmented Control */

export interface SegmentedOption<T extends string = string> {
  value: T;
  label: string;
  count?: number | null;
  icon?: ReactNode;
}

export function SegmentedControl<T extends string = string>({
  value,
  options,
  onChange,
  ariaLabel,
  size = 'md',
  style,
}: {
  value: T;
  options: readonly SegmentedOption<T>[];
  onChange: (value: T) => void;
  ariaLabel: string;
  size?: 'sm' | 'md';
  style?: CSSProperties;
}) {
  return (
    <div
      role="group"
      aria-label={ariaLabel}
      className={styles.segmented}
      data-size={size}
      style={style}
    >
      {options.map((opt) => {
        const active = opt.value === value;
        return (
          <button
            key={opt.value}
            type="button"
            aria-pressed={active}
            onClick={() => onChange(opt.value)}
            className={`${styles.segmentBtn}${active ? ` ${styles.segmentBtnActive}` : ''}`}
          >
            {opt.icon}
            <span>{opt.label}</span>
            {opt.count !== undefined && opt.count !== null && (
              <span className={styles.segmentCount}>{opt.count}</span>
            )}
          </button>
        );
      })}
    </div>
  );
}

/* ------------------------------------------------------------------ Avatar */

export function Avatar({
  src,
  name,
  username,
  size = 32,
  ring = 'subtle',
  alt = '',
  className,
  style,
}: {
  src?: string | null;
  name?: string | null;
  username?: string | null;
  size?: number;
  ring?: 'none' | 'subtle' | 'accent' | 'gold' | 'silver' | 'bronze';
  alt?: string;
  className?: string;
  style?: CSSProperties;
}) {
  const resolved = useMemo(() => avatarUrl(src, API_BASE_URL), [src]);
  const [failedSrc, setFailedSrc] = useState<string | null>(null);
  const showImage = Boolean(resolved) && failedSrc !== resolved;
  const fallbackText = initials(name || username, '?');
  const fontSize = Math.max(10, Math.round(size * 0.36));

  const ringClass =
    ring === 'subtle'
      ? styles.avatarRingSubtle
      : ring === 'accent'
        ? styles.avatarRingAccent
        : ring === 'gold'
          ? styles.avatarRingGold
          : ring === 'silver'
            ? styles.avatarRingSilver
            : ring === 'bronze'
              ? styles.avatarRingBronze
              : '';

  return (
    <span
      className={[styles.avatar, ringClass, className ?? ''].filter(Boolean).join(' ')}
      style={{ width: size, height: size, fontSize, ...style }}
      aria-hidden={alt === '' ? true : undefined}
    >
      {showImage && resolved ? (
        // eslint-disable-next-line @next/next/no-img-element
        <img
          src={resolved}
          alt={alt}
          className={styles.avatarImg}
          onError={() => setFailedSrc(resolved)}
        />
      ) : (
        <span>{fallbackText}</span>
      )}
    </span>
  );
}

/* ------------------------------------------------------------ Status Badge */

export type BadgeTone = 'neutral' | 'brand' | 'success' | 'warning' | 'danger' | 'info' | 'premium';
export type StatusTone = BadgeTone;

export function StatusBadge({
  label,
  children,
  tone = 'neutral',
  dot = false,
  icon,
  style,
}: {
  label?: ReactNode;
  children?: ReactNode;
  tone?: BadgeTone;
  dot?: boolean;
  icon?: ReactNode;
  style?: CSSProperties;
}) {
  return (
    <span className={`${styles.badge} ${styles[`badge_${tone}`]}`} style={style}>
      {dot && <span className={styles.badgeDot} aria-hidden="true" />}
      {icon}
      <span>{children ?? label}</span>
    </span>
  );
}

/* ------------------------------------------------------------- Metric Card */

export type MetricAccent =
  | 'coral'
  | 'green'
  | 'amber'
  | 'red'
  | 'blue'
  | 'neutral'
  | 'brand'
  | 'success'
  | 'warning'
  | 'danger'
  | 'info';

const METRIC_ACCENT_MAP: Record<MetricAccent, 'coral' | 'green' | 'amber' | 'red' | 'blue' | 'neutral'> = {
  coral: 'coral',
  brand: 'coral',
  green: 'green',
  success: 'green',
  amber: 'amber',
  warning: 'amber',
  red: 'red',
  danger: 'red',
  blue: 'blue',
  info: 'blue',
  neutral: 'neutral',
};

export function MetricCard({
  label,
  value,
  hint,
  sub,
  icon,
  accent = 'neutral',
  children,
  style,
}: {
  label: string;
  value: ReactNode;
  hint?: ReactNode;
  sub?: ReactNode;
  icon?: ReactNode;
  accent?: MetricAccent;
  children?: ReactNode;
  style?: CSSProperties;
}) {
  const mappedAccent = METRIC_ACCENT_MAP[accent];
  const effectiveHint = hint ?? sub;
  return (
    <article className={`${styles.metricCard} ${styles[`metricAccent_${mappedAccent}`]}`} style={style}>
      <div className={styles.metricHead}>
        <span className={styles.metricLabel}>{label}</span>
        {icon && (
          <span className={styles.metricIconWrap} aria-hidden="true">
            {icon}
          </span>
        )}
      </div>
      <div className={styles.metricValue}>{value}</div>
      {children}
      {effectiveHint && <div className={styles.metricHint}>{effectiveHint}</div>}
    </article>
  );
}

/* ------------------------------------------------------------- Copyable ID */

export function CopyableId({
  value,
  prefix = '',
  maxChars = 12,
  chars,
  label,
}: {
  value: string;
  prefix?: string;
  maxChars?: number;
  chars?: number;
  label?: string;
}) {
  const [copied, setCopied] = useState(false);
  const limit = chars ?? maxChars;
  const formattedPrefix = prefix && !/[\s:#-]$/.test(prefix) ? `${prefix} ` : prefix;
  const display =
    value.length > limit + 4
      ? `${formattedPrefix}${value.slice(0, Math.max(4, Math.ceil(limit * 0.65)))}…${value.slice(-4)}`
      : `${formattedPrefix}${value}`;

  const handleCopy = async () => {
    try {
      await navigator.clipboard?.writeText(value);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1400);
    } catch {
      // Ignore clipboard permission denial
    }
  };

  return (
    <button
      type="button"
      onClick={() => void handleCopy()}
      title={copied ? 'Copied!' : `Copy ${label ?? value}`}
      aria-label={copied ? `Copied ${label ?? value}` : `Copy ${label ?? value}`}
      className={styles.copyId}
    >
      <span className={styles.copyIdText}>{copied ? 'Copied' : display}</span>
      <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        {copied ? (
          <path d="M20 6 9 17l-5-5" />
        ) : (
          <>
            <rect x="9" y="9" width="11" height="11" rx="2" />
            <path d="M15 9V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v7a2 2 0 0 0 2 2h3" />
          </>
        )}
      </svg>
    </button>
  );
}

/* ------------------------------------------------------------------- Modal */

export function Modal({
  open = true,
  title,
  description,
  footer,
  onClose,
  children,
  maxWidth = 500,
}: {
  open?: boolean;
  title: string;
  description?: ReactNode;
  footer?: ReactNode;
  onClose: () => void;
  children?: ReactNode;
  maxWidth?: number;
}) {
  const titleId = useId();
  const dialogRef = useRef<HTMLDivElement>(null);
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;

  useEffect(() => {
    if (!open) return;
    const prev = document.activeElement as HTMLElement | null;
    dialogRef.current?.focus();
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        onCloseRef.current();
      }
    };
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('keydown', onKey);
      prev?.focus?.();
    };
  }, [open]);

  if (!open || typeof document === 'undefined') return null;

  return createPortal(
    <div
      className={styles.modalBackdrop}
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose();
      }}
    >
      <div
        ref={dialogRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        tabIndex={-1}
        className={styles.modalDialog}
        style={{ width: `min(100%, ${maxWidth}px)` }}
      >
        <div className={styles.modalHeader}>
          <div style={{ minWidth: 0 }}>
            <h2 id={titleId} className={styles.modalTitle}>
              {title}
            </h2>
            {description && (
              <p style={{ margin: '4px 0 0', fontSize: 12.5, color: 'var(--text2)', lineHeight: 1.45 }}>
                {description}
              </p>
            )}
          </div>
          <button
            type="button"
            aria-label="Close dialog"
            onClick={onClose}
            className={styles.menuTriggerIcon}
          >
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round">
              <path d="M18 6 6 18M6 6l12 12" />
            </svg>
          </button>
        </div>
        {children}
        {footer && (
          <div style={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'flex-end', gap: 8, marginTop: 18, paddingTop: 14, borderTop: '1px solid var(--border)' }}>
            {footer}
          </div>
        )}
      </div>
    </div>,
    document.body,
  );
}

/* -------------------------------------------------------------- Pagination */

export function Pagination({
  page,
  totalPages,
  totalItems,
  pageSize,
  onPageChange,
  disabled = false,
  itemLabel = 'items',
}: {
  page: number;
  totalPages: number;
  totalItems?: number;
  pageSize?: number;
  onPageChange: (page: number) => void;
  disabled?: boolean;
  itemLabel?: string;
}) {
  if (totalPages <= 1 && (!totalItems || totalItems === 0)) return null;
  const safeTotalPages = Math.max(1, totalPages);
  const start = totalItems && pageSize ? (page - 1) * pageSize + 1 : null;
  const end = totalItems && pageSize ? Math.min(totalItems, page * pageSize) : null;

  const pages: number[] = [];
  const windowStart = Math.max(1, page - 2);
  const windowEnd = Math.min(safeTotalPages, windowStart + 4);
  for (let p = Math.max(1, windowEnd - 4); p <= windowEnd; p += 1) {
    pages.push(p);
  }

  return (
    <nav aria-label="Pagination" className={styles.pagination}>
      <span className="ac-tabular">
        {start !== null && end !== null && totalItems !== undefined
          ? `Showing ${start}–${end} of ${totalItems} ${itemLabel}`
          : `Page ${page} of ${safeTotalPages}`}
      </span>
      <div className={styles.paginationControls}>
        <button
          type="button"
          disabled={disabled || page <= 1}
          onClick={() => onPageChange(page - 1)}
          className={styles.pageBtn}
        >
          Previous
        </button>
        {pages.map((p) => (
          <button
            key={p}
            type="button"
            disabled={disabled}
            aria-current={p === page ? 'page' : undefined}
            onClick={() => onPageChange(p)}
            className={`${styles.pageBtn}${p === page ? ` ${styles.pageBtnActive}` : ''}`}
          >
            {p}
          </button>
        ))}
        <button
          type="button"
          disabled={disabled || page >= safeTotalPages}
          onClick={() => onPageChange(page + 1)}
          className={styles.pageBtn}
        >
          Next
        </button>
      </div>
    </nav>
  );
}
