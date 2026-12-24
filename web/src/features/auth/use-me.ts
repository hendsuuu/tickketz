"use client";

import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { User } from "@/lib/types";

export const useMe = () => useQuery({ queryKey: ["me"], staleTime: 60_000, queryFn: () => api<User | null>("/v1/me") });
