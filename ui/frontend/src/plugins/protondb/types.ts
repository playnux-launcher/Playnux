// Shape returned by the ProtonDB plugin through the compatibility field.
export interface RecentReport {
  rating: string;
  proton_version: string;
  timestamp: number;
}

export interface Intelligence {
  app_id: string;
  available: boolean;
  tier: string;
  confidence?: string;
  total_reports: number;
  recommended?: string;
  recommended_tier?: string;
  sample_size?: number;
  positive_reports?: number;
  native_available?: boolean;
  basis?: string;
  recent?: RecentReport[];
  url: string;
  error?: string;
}
