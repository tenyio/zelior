import { useId, useState } from "react"
import { format, parseISO, startOfMonth, isSameMonth } from "date-fns"
import { CalendarDays, ChevronDown } from "lucide-react"
import { zhCN } from "react-day-picker/locale"
import { Button } from "@/components/ui/button"
import { Calendar } from "@/components/ui/calendar"
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover"
import { useIsMobile } from "@/hooks/use-mobile"
import {
  Dialog,
  DialogContent,
  DialogTrigger,
  DialogTitle,
} from "@/components/ui/dialog"
import { cn } from "@/lib/utils"

export function BirthdayPicker({
  value,
  disabled,
  onChange,
}: {
  value: string
  disabled: boolean
  onChange: (birthday: string) => void
}) {
  const id = useId()
  const [open, setOpen] = useState(false)
  // Match the server's UTC+8 birthday boundary without converting the selected calendar day.
  const [today] = useState(() =>
    parseISO(
      new Date(Date.now() + 8 * 60 * 60 * 1000).toISOString().slice(0, 10)
    )
  )
  const selected = value ? parseISO(value) : undefined
  const [month, setMonth] = useState(() => startOfMonth(selected ?? today))

  function choose(date?: Date) {
    onChange(date ? format(date, "yyyy-MM-dd") : "")
    setOpen(false)
  }

  const mobile = useIsMobile()
  const popup = {
    open,
    onOpenChange: (next: boolean) => {
      if (next) setMonth(startOfMonth(selected ?? today))
      setOpen(next)
    },
  }
  const trigger = (
    <Button
      id={id}
      type="button"
      variant="outline"
      disabled={disabled}
      className={cn(
        "w-full justify-start gap-2.5 font-normal tabular-nums aria-expanded:border-ring aria-expanded:bg-background aria-expanded:ring-2 aria-expanded:ring-ring/20 [&[aria-expanded=true]_.birthday-chevron]:rotate-180",
        !selected && "text-muted-foreground"
      )}
    >
      <CalendarDays className="text-muted-foreground" aria-hidden="true" />
      {selected ? format(selected, "yyyy 年 M 月 d 日") : "请选择出生日期"}
      <ChevronDown
        aria-hidden="true"
        className="birthday-chevron ml-auto size-3.5 text-muted-foreground transition-transform"
      />
    </Button>
  )
  const calendar = (
    <>
      {" "}
      <Calendar
        mode="single"
        required
        locale={zhCN}
        selected={selected}
        month={month}
        onMonthChange={setMonth}
        today={today}
        startMonth={parseISO("0001-01-01")}
        endMonth={today}
        disabled={{ after: today }}
        captionLayout="dropdown"
        reverseYears
        showOutsideDays={false}
        formatters={{
          formatYearDropdown: (date) => format(date, "yyyy年"),
        }}
        onSelect={choose}
        autoFocus
        className="mx-auto p-3 tabular-nums [--cell-radius:0.625rem] [--cell-size:clamp(2rem,min(12vw,5.3dvh),2.5rem)]"
        classNames={{
          month: "flex w-full flex-col gap-2.5",
          dropdowns: "flex items-center justify-center gap-1.5",
          dropdown_root:
            "relative rounded-lg bg-muted/70 transition-colors hover:bg-muted focus-within:ring-2 focus-within:ring-ring/50",
          dropdown:
            "absolute inset-0 w-full cursor-pointer bg-popover opacity-0",
          caption_label:
            "flex h-8 items-center gap-1 whitespace-nowrap px-1.5 text-sm font-semibold select-none [&>svg]:size-3.5 [&>svg]:text-muted-foreground",
          weekdays: "flex border-t pt-2",
          weekday:
            "flex-1 pb-1 text-center text-xs font-medium text-muted-foreground",
          week: "flex w-full",
          day: "relative aspect-square w-full p-0 text-center [&>button]:rounded-full [&>button]:focus-visible:ring-inset [&>button]:data-[selected-single=true]:font-semibold [&>button]:data-[selected-single=true]:shadow-sm",
          today:
            "after:pointer-events-none after:absolute after:bottom-1 after:left-1/2 after:z-20 after:size-1 after:-translate-x-1/2 after:rounded-full after:bg-primary data-[selected=true]:after:bg-primary-foreground",
          disabled: "text-muted-foreground/65 [&>button]:disabled:opacity-100",
        }}
      />
      <div className="flex items-center justify-between border-t bg-muted/20 px-2 py-1.5">
        <Button
          variant="ghost"
          size="sm"
          type="button"
          disabled={isSameMonth(month, today)}
          onClick={() => setMonth(startOfMonth(today))}
        >
          回到本月
        </Button>
        <Button
          variant="ghost"
          size="sm"
          type="button"
          className="text-muted-foreground"
          disabled={!value}
          onClick={() => choose()}
        >
          清除生日
        </Button>
      </div>
    </>
  )
  return (
    <div className="grid w-full gap-2 text-sm font-medium">
      <label htmlFor={id}>生日</label>
      {mobile ? (
        <Dialog {...popup}>
          <DialogTrigger asChild>{trigger}</DialogTrigger>
          <DialogContent
            aria-describedby={undefined}
            className="max-h-[95dvh] w-[19rem] max-w-[calc(100vw-1rem)] grid-cols-1 gap-0 overflow-y-auto p-0"
          >
            <DialogTitle className="px-4 pt-3 pb-1 text-sm">
              选择生日
            </DialogTitle>
            {calendar}
          </DialogContent>
        </Dialog>
      ) : (
        <Popover {...popup}>
          <PopoverTrigger asChild>{trigger}</PopoverTrigger>
          <PopoverContent
            aria-label="选择生日"
            align="start"
            collisionPadding={10}
            sideOffset={6}
            className="max-h-[var(--radix-popover-content-available-height)] w-auto [scrollbar-width:thin] gap-0 overflow-y-auto overscroll-contain rounded-xl p-0 shadow-lg"
          >
            {calendar}
          </PopoverContent>
        </Popover>
      )}
    </div>
  )
}
