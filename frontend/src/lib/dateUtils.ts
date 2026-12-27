function pad(n: number): string {
    return n.toString().padStart(2, '0');
}

// Formata como "YYYY-MM-DDTHH:MM:SS" local, sem conversão de fuso.
export function toLocalISO(date: Date): string {
    return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T` +
        `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`;
}

export function toDateOnly(date: Date): string {
    return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

export function startOfDay(date: Date): Date {
    const d = new Date(date);
    d.setHours(0, 0, 0, 0);
    return d;
}

export function addDays(date: Date, days: number): Date {
    const d = new Date(date);
    d.setDate(d.getDate() + days);
    return d;
}

export function startOfWeek(date: Date): Date {
    const d = startOfDay(date);
    d.setDate(d.getDate() - d.getDay()); // domingo como início da semana
    return d;
}

export function startOfMonth(date: Date): Date {
    return new Date(date.getFullYear(), date.getMonth(), 1);
}

export function addMonths(date: Date, months: number): Date {
    return new Date(date.getFullYear(), date.getMonth() + months, 1);
}

const weekdayLabels = ['dom', 'seg', 'ter', 'qua', 'qui', 'sex', 'sáb'];
const monthLabels = [
    'janeiro', 'fevereiro', 'março', 'abril', 'maio', 'junho',
    'julho', 'agosto', 'setembro', 'outubro', 'novembro', 'dezembro',
];

export function formatWeekday(date: Date): string {
    return weekdayLabels[date.getDay()];
}

export function formatMonthYear(date: Date): string {
    return `${monthLabels[date.getMonth()]} de ${date.getFullYear()}`;
}

export function formatDateLong(date: Date): string {
    return `${date.getDate()} de ${monthLabels[date.getMonth()]} de ${date.getFullYear()}`;
}

export function formatTime(isoLocal: string): string {
    const timePart = isoLocal.split('T')[1] ?? '';
    return timePart.slice(0, 5);
}

export function isSameDay(a: Date, b: Date): boolean {
    return a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate();
}

// Formata uma string "YYYY-MM-DD" (sem componente de hora) diretamente como
// "DD/MM/AAAA", sem passar por Date/fuso horário — new Date("YYYY-MM-DD")
// interpreta como meia-noite UTC, o que exibe o dia anterior em fusos
// negativos (ex: America/Sao_Paulo) ao usar toLocaleDateString.
export function formatDateOnlyBR(dateOnly: string): string {
    const [y, m, d] = dateOnly.split('-');
    return `${d}/${m}/${y}`;
}
