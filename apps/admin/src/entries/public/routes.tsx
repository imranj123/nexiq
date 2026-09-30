import { RouteError } from "@/components/errors";
import { NotFound } from "@/components/errors";
import { Login } from "@/features/auth/login";
import {
  AcceptInvite,
  FindWorkspaces,
  ForgotPassword,
  ResetPassword,
  VerifyEmail,
} from "@/features/auth/simple-pages";
import { Privacy, Terms } from "@/features/public/legal";
import { ClaimLinkPicker, OrgPicker } from "@/features/public/org-picker";
import { SignupPage, SignupVerify } from "@/features/public/signup";
import { RequireSession } from "@/lib/session";
import type { RouteObject } from "react-router-dom";

// app.<domain>: signing in, picking an organization, and the pages emails
// link to.
export const routes: RouteObject[] = [
  {
    errorElement: <RouteError />,
    children: [
      {
        path: "/",
        element: (
          <RequireSession scope="account">
            <OrgPicker />
          </RequireSession>
        ),
      },
      {
        path: "/claim",
        element: (
          <RequireSession scope="account">
            <ClaimLinkPicker />
          </RequireSession>
        ),
      },
      { path: "/login", element: <Login /> },
      { path: "/forgot-password", element: <ForgotPassword /> },
      { path: "/reset-password", element: <ResetPassword /> },
      { path: "/invite", element: <AcceptInvite /> },
      { path: "/verify-email", element: <VerifyEmail /> },
      { path: "/find", element: <FindWorkspaces /> },
      { path: "/signup", element: <SignupPage /> },
      { path: "/signup/verify", element: <SignupVerify /> },
      { path: "/terms", element: <Terms /> },
      { path: "/privacy", element: <Privacy /> },
      { path: "*", element: <NotFound /> },
    ],
  },
];
