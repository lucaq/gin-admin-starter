export interface UserProfileInput {
  nickname: string;
  gender: string;
  phone: string;
  email: string;
  avatar: string;
}

export interface LoginLogRecord {
  id: number;
  userId: number;
  username: string;
  loginAt: string;
  ip: string;
  location: string;
  device: string;
  status: "success" | "failed";
  message: string;
}

export interface AccountSessionRecord {
  id: string;
  device: string;
  ip: string;
  location: string;
  loginAt: string;
  lastActiveAt: string;
  current: boolean;
}

export interface SecuritySummary {
  passwordChangedAt: string | null;
  mustChangePassword: boolean;
  activeSessions: number;
}
