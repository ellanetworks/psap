import { useQuery } from "@tanstack/react-query";
import { apiFetch } from "@/queries/utils";

export interface MapTiles {
  tile_url: string;
  attribution: string;
  max_zoom: number;
}

export const getMap = () => apiFetch<MapTiles>("/api/v1/map");

export const useMapTiles = () =>
  useQuery({ queryKey: ["map"], queryFn: getMap, staleTime: Infinity }).data;
