/** Midnight, `days` days after the day of `date`. Goes through the calendar, so clock changes are safe. */
export function addDays(date: Date, days: number): Date {
  return new Date(date.getFullYear(), date.getMonth(), date.getDate() + days);
}

/** Midnight on the Monday of the week of `date`. */
export function startOfWeek(date: Date): Date {
  return addDays(date, -((date.getDay() + 6) % 7));
}

/** Time given to a meal added straight to a day; the entry dialog changes it. */
const DEFAULT_MEAL_HOUR = 19;

/** `day`, at the time of `from`, else at the usual time of a meal. */
export function moveToDay(day: Date, from?: Date): Date {
  return new Date(
    day.getFullYear(),
    day.getMonth(),
    day.getDate(),
    from?.getHours() ?? DEFAULT_MEAL_HOUR,
    from?.getMinutes() ?? 0,
  );
}
