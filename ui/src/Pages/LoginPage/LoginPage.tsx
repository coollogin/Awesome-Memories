import React, { useEffect, useState } from 'react'
import { useQuery, gql, useMutation } from '@apollo/client'
import { useForm } from 'react-hook-form'
import { INITIAL_SETUP_QUERY, login } from './loginUtilities'
import { authToken } from '../../helpers/authentication'

import { useTranslation } from 'react-i18next'
import { Helmet } from 'react-helmet'
import { useNavigate } from 'react-router'
import { TextField } from '../../primitives/form/Input'
import MessageBox from '../../primitives/form/MessageBox'
import { CheckInitialSetup } from './__generated__/CheckInitialSetup'
import { Authorize, AuthorizeVariables } from './__generated__/Authorize'

const authorizeMutation = gql`
  mutation Authorize($username: String!, $password: String!) {
    authorizeUser(username: $username, password: $password) {
      success
      status
      token
      retryAfterSeconds
    }
  }
`

const LogoHeader = () => {
  const { t } = useTranslation()

  return (
    <div className="flex justify-center flex-col mb-14 mt-20">
      <img
        className="h-24"
        src={import.meta.env.BASE_URL + 'awesome-memories-logo.svg'}
        alt="Awesome Memories logo"
      />
      <h1 className="text-3xl text-center mt-4">
        {t('login_page.welcome', 'Welcome to Awesome Memories')}
      </h1>
    </div>
  )
}

const formatRemainingTime = (totalSeconds: number) => {
  const hours = Math.floor(totalSeconds / 3600)
  const minutes = Math.floor((totalSeconds % 3600) / 60)
  const seconds = totalSeconds % 60
  const twoDigits = (value: number) => String(value).padStart(2, '0')

  return hours > 0
    ? `${hours}:${twoDigits(minutes)}:${twoDigits(seconds)}`
    : `${minutes}:${twoDigits(seconds)}`
}

const LoginForm = () => {
  const { t } = useTranslation()
  const {
    register,
    handleSubmit,
    formState: { errors: formErrors },
  } = useForm<LoginInputs>()

  const [blockedUntil, setBlockedUntil] = useState<number | null>(null)
  const [remainingSeconds, setRemainingSeconds] = useState(0)

  useEffect(() => {
    if (blockedUntil === null) {
      setRemainingSeconds(0)
      return
    }

    const updateRemaining = () => {
      const remaining = Math.max(
        0,
        Math.ceil((blockedUntil - Date.now()) / 1000)
      )
      setRemainingSeconds(remaining)
      if (remaining === 0) {
        setBlockedUntil(null)
      }
    }

    updateRemaining()
    const intervalId = window.setInterval(updateRemaining, 1000)
    return () => window.clearInterval(intervalId)
  }, [blockedUntil])

  const [authorize, { loading, data }] = useMutation<
    Authorize,
    AuthorizeVariables
  >(authorizeMutation, {
    onCompleted: data => {
      const { success, token, retryAfterSeconds } = data.authorizeUser

      if (retryAfterSeconds > 0) {
        setBlockedUntil(Date.now() + retryAfterSeconds * 1000)
        setRemainingSeconds(retryAfterSeconds)
      }

      if (success && token) {
        login(token)
      }
    },
  })

  const isBlocked = remainingSeconds > 0

  const onSubmit = (data: LoginInputs) => {
    if (loading || isBlocked) return

    authorize({
      variables: {
        username: data.username,
        password: data.password,
      },
    })
  }

  const errorMessage = isBlocked
    ? t('login_page.too_many_attempts', {
        time: formatRemainingTime(remainingSeconds),
        defaultValue: 'Too many sign-in attempts. Try again in {{time}}.',
      })
    : data &&
      !data.authorizeUser.success &&
      data.authorizeUser.retryAfterSeconds === 0
    ? data.authorizeUser.status
    : null

  return (
    <form
      className="mx-auto max-w-[500px] px-4"
      onSubmit={handleSubmit(onSubmit)}
      // loading={loading || (data && data.authorizeUser.success)}
    >
      <TextField
        sizeVariant="big"
        focusRing={false}
        wrapperClassName="my-6"
        className="w-full dark:focus:border-blue-400"
        label={t('login_page.field.username', 'Username')}
        {...register('username', { required: true })}
        error={
          formErrors.username?.type == 'required'
            ? 'Please enter a username'
            : undefined
        }
      />
      <TextField
        sizeVariant="big"
        fullWidth
        focusRing={false}
        wrapperClassName="my-6"
        className="w-full dark:focus:border-blue-400"
        type="password"
        label={t('login_page.field.password', 'Password')}
        {...register('password')}
      />
      <input
        type="submit"
        disabled={loading || isBlocked}
        value={t('login_page.field.submit', 'Sign in')}
        className="rounded-md px-8 py-2 mt-2 focus:outline-none cursor-pointer bg-gradient-to-bl from-[#FF8246] to-[#D6264D] text-white font-semibold focus:ring-2 focus:ring-red-200 disabled:cursor-default disabled:opacity-80"
      />
      <MessageBox
        message={errorMessage}
        show={!!errorMessage}
        type="negative"
      />
    </form>
  )
}

type LoginInputs = {
  username: string
  password: string
}

const LoginPage = () => {
  const { t } = useTranslation()
  const navigate = useNavigate()

  const { data: initialSetupData } = useQuery<CheckInitialSetup>(
    INITIAL_SETUP_QUERY,
    { variables: {} }
  )

  useEffect(() => {
    if (authToken()) navigate('/')
  }, [])

  useEffect(() => {
    if (initialSetupData?.siteInfo?.initialSetup) navigate('/initialSetup')
  }, [initialSetupData?.siteInfo?.initialSetup])

  if (authToken() || initialSetupData?.siteInfo?.initialSetup) {
    return null
  }

  return (
    <>
      <Helmet>
        <title>{t('title.login', 'Login')} - Awesome Memories</title>
      </Helmet>
      <div>
        <LogoHeader />
        <LoginForm />
      </div>
    </>
  )
}

export default LoginPage
