import { Bot, Home, LifeBuoy, LineChart, Settings, Telescope, Wallet } from "lucide-react";
import type { LinkProps } from "@tanstack/react-router";
import type { LucideIcon } from "lucide-react";

export type NavItem = {
  href: NonNullable<LinkProps["to"]>;
  label: string;
  short: string;
  icon: LucideIcon;
  mobile: boolean;
};

export const NAV: NavItem[] = [
  { href: "/", label: "Inicio", short: "Inicio", icon: Home, mobile: true },
  { href: "/inversiones", label: "Inversiones", short: "Cartera", icon: LineChart, mobile: true },
  { href: "/presupuesto", label: "Presupuesto", short: "Gastos", icon: Wallet, mobile: true },
  { href: "/colchon", label: "Colchón", short: "Colchón", icon: LifeBuoy, mobile: false },
  { href: "/proyecciones", label: "Proyecciones", short: "Futuro", icon: Telescope, mobile: true },
  { href: "/asistente", label: "Asistente", short: "Asistente", icon: Bot, mobile: true },
  { href: "/ajustes", label: "Ajustes", short: "Ajustes", icon: Settings, mobile: false },
];

export function isActive(pathname: string, href: string) {
  return href === "/" ? pathname === "/" : pathname === href || pathname.startsWith(`${href}/`);
}
