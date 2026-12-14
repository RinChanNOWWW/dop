import { useEffect, useRef, useState } from 'react'
import { Check, ChevronDown } from 'lucide-react'

interface SelectDropdownProps {
  value: string
  options: string[]
  placeholder?: string
  onChange: (value: string) => void
}

export function SelectDropdown({
  value,
  options,
  placeholder = '请选择...',
  onChange,
}: SelectDropdownProps) {
  const [open, setOpen] = useState(false)
  const [openUpward, setOpenUpward] = useState(false)
  const [highlightIndex, setHighlightIndex] = useState<number>(() =>
    Math.max(0, options.indexOf(value))
  )
  const containerRef = useRef<HTMLDivElement | null>(null)
  const listRef = useRef<HTMLDivElement | null>(null)

  useEffect(() => {
    if (!open) return
    const handleClickOutside = (e: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(e.target as Node)) {
        setOpen(false)
      }
    }
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault()
        e.stopPropagation()
        setOpen(false)
      } else if (e.key === 'ArrowDown') {
        e.preventDefault()
        setHighlightIndex((prev) => (prev + 1) % Math.max(1, options.length))
      } else if (e.key === 'ArrowUp') {
        e.preventDefault()
        setHighlightIndex((prev) => (prev - 1 + options.length) % Math.max(1, options.length))
      } else if (e.key === 'Enter' || e.key === ' ') {
        e.preventDefault()
        if (options[highlightIndex] !== undefined) {
          onChange(options[highlightIndex])
          setOpen(false)
        }
      }
    }
    document.addEventListener('mousedown', handleClickOutside)
    // Capture phase so Escape closes dropdown before parent drawer listens for Escape.
    window.addEventListener('keydown', handleKeyDown, true)
    return () => {
      document.removeEventListener('mousedown', handleClickOutside)
      window.removeEventListener('keydown', handleKeyDown, true)
    }
  }, [open, options, highlightIndex, onChange])

  useEffect(() => {
    if (open && listRef.current) {
      const el = listRef.current.children[highlightIndex] as HTMLElement | undefined
      el?.scrollIntoView({ block: 'nearest' })
    }
  }, [open, highlightIndex])

  const toggleOpen = () => {
    if (!open && containerRef.current) {
      const rect = containerRef.current.getBoundingClientRect()
      const spaceBelow = window.innerHeight - rect.bottom
      const spaceAbove = rect.top
      setOpenUpward(spaceBelow < 220 && spaceAbove > spaceBelow)
      setHighlightIndex(Math.max(0, options.indexOf(value)))
    }
    setOpen((prev) => !prev)
  }

  return (
    <div ref={containerRef} className="relative">
      <button
        type="button"
        role="combobox"
        aria-expanded={open}
        aria-haspopup="listbox"
        onClick={toggleOpen}
        className={`flex w-full items-center justify-between gap-2 rounded-xl border px-3.5 py-2.5 text-left text-sm transition outline-none cursor-pointer
          ${
            open
              ? 'border-indigo-500 bg-white ring-2 ring-indigo-500/20 dark:border-indigo-500 dark:bg-slate-800'
              : 'border-slate-200 bg-white hover:border-slate-300 dark:border-slate-700 dark:bg-slate-800 dark:hover:border-slate-600'
          }`}
      >
        <span
          className={`truncate ${
            value ? 'text-slate-900 dark:text-slate-100' : 'text-slate-400 dark:text-slate-500'
          }`}
        >
          {value || placeholder}
        </span>
        <ChevronDown
          className={`h-4 w-4 shrink-0 text-slate-400 transition-transform duration-150 ${
            open ? 'rotate-180 text-indigo-500' : ''
          }`}
        />
      </button>

      {open && (
        <div
          ref={listRef}
          role="listbox"
          className={`animate-dropdown absolute left-0 right-0 z-50 max-h-60 overflow-y-auto rounded-xl border border-slate-200/90 bg-white p-1.5 shadow-xl shadow-slate-900/12 dark:border-slate-700/90 dark:bg-slate-800 dark:shadow-black/50 ${
            openUpward ? 'bottom-full mb-1.5' : 'top-full mt-1.5'
          }`}
        >
          {options.map((opt, idx) => {
            const selected = opt === value
            const highlighted = idx === highlightIndex
            return (
              <button
                key={opt}
                type="button"
                role="option"
                aria-selected={selected}
                onMouseEnter={() => setHighlightIndex(idx)}
                onClick={() => {
                  onChange(opt)
                  setOpen(false)
                }}
                className={`flex w-full items-center justify-between gap-2 rounded-lg px-3 py-2 text-left text-sm transition cursor-pointer ${
                  selected
                    ? 'bg-indigo-50 font-medium text-indigo-700 dark:bg-indigo-950/70 dark:text-indigo-300'
                    : highlighted
                      ? 'bg-slate-100 text-slate-900 dark:bg-slate-700/70 dark:text-slate-100'
                      : 'text-slate-700 dark:text-slate-200'
                }`}
              >
                <span className="truncate">{opt}</span>
                {selected && (
                  <Check className="h-4 w-4 shrink-0 text-indigo-600 dark:text-indigo-400" />
                )}
              </button>
            )
          })}
        </div>
      )}
    </div>
  )
}
