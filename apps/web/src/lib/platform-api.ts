import "server-only";

export interface PlatformHealth {
  available: boolean;
  service: string;
  version: string;
  environment: string;
  status: string;
}

interface HealthResponse {
  success: boolean;
  data?: {
    service?: string;
    version?: string;
    environment?: string;
    status?: string;
  };
}

const apiBaseUrl = process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081";

export async function getPlatformHealth(): Promise<PlatformHealth> {
  try {
    const response = await fetch(`${apiBaseUrl}/health/ready`, {
      cache: "no-store",
      headers: {
        Accept: "application/json",
      },
      signal: AbortSignal.timeout(2_000),
    });

    if (!response.ok) {
      throw new Error(`Platform API returned ${response.status}`);
    }

    const payload = (await response.json()) as HealthResponse;

    if (!payload.success || !payload.data) {
      throw new Error("Platform API returned an invalid health payload");
    }

    return {
      available: true,
      service: payload.data.service ?? "lms-platform-api",
      version: payload.data.version ?? "unknown",
      environment: payload.data.environment ?? "unknown",
      status: payload.data.status ?? "ready",
    };
  } catch {
    return {
      available: false,
      service: "lms-platform-api",
      version: "unavailable",
      environment: "unknown",
      status: "offline",
    };
  }
}
