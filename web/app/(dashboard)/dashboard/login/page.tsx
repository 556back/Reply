import { LoginForm } from "@/components/login-form"
import { Suspense } from "react"

export default function LoginPage() {
  return (
    <main className="min-h-svh bg-white">
      <Suspense fallback={null}>
        <LoginForm />
      </Suspense>
    </main>
  )
}
