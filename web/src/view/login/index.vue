<template>
  <div id="userLayout" class="login-page">
    <!-- 化工装置主题背景：精馏塔 / 反应釜 / 储罐区 / 硅氧烷分子结构 -->
    <div class="login-bg" />
    <div class="login-veil" />

    <div class="login-wrap">
      <!-- 左：登录卡片 -->
      <div class="login-card">
        <div class="login-logo">
          <Logo :size="5" />
        </div>

        <div class="login-head">
          <p class="login-company">湖北隆桥硅材料有限公司</p>
          <!-- 12 个字放一行会挤，刻意拆成两行：品牌名 + 平台定位 -->
          <h1 class="login-title">
            隆桥硅材料<span class="login-title-sub">工业互联网平台</span>
          </h1>
          <p class="login-slogan">有机硅副产物综合利用 · 全流程数字化管控</p>
        </div>

        <el-form
          ref="loginForm"
          :model="loginFormData"
          :rules="rules"
          :validate-on-rule-change="false"
          @keyup.enter="submitForm"
        >
          <el-form-item prop="username" class="mb-5">
            <el-input
              v-model="loginFormData.username"
              size="large"
              placeholder="请输入用户名"
              suffix-icon="user"
            />
          </el-form-item>
          <el-form-item prop="password" class="mb-5">
            <el-input
              v-model="loginFormData.password"
              show-password
              size="large"
              type="password"
              placeholder="请输入密码"
            />
          </el-form-item>
          <el-form-item v-if="loginFormData.openCaptcha" prop="captcha" class="mb-5">
            <div class="flex w-full justify-between">
              <el-input
                v-model="loginFormData.captcha"
                placeholder="请输入验证码"
                size="large"
                class="flex-1 mr-4"
              />
              <div class="captcha-box">
                <img
                  v-if="picPath"
                  class="w-full h-full"
                  :src="picPath"
                  alt="请输入验证码"
                  @click="loginVerify()"
                />
              </div>
            </div>
          </el-form-item>
          <el-form-item class="mb-4">
            <el-button
              class="login-btn"
              type="primary"
              size="large"
              @click="submitForm"
            >
              登 录
            </el-button>
          </el-form-item>
          <el-form-item v-if="isDev" class="mb-4">
            <el-button class="login-btn" type="primary" size="large" @click="checkInit">
              前往初始化
            </el-button>
          </el-form-item>
        </el-form>

        <div class="login-foot">
          建议使用 Chrome / Edge 浏览器 · 内网部署
        </div>
      </div>

      <!-- 右：平台能力说明 -->
      <div class="login-brand hidden lg:block">
        <div class="brand-eyebrow">
          <span class="brand-dot" />
          SILICONE INDUSTRIAL INTERNET PLATFORM
        </div>
        <h2 class="brand-title">
          副产物综合利用<br />
          全流程数字化管控
        </h2>
        <p class="brand-desc">
          从低沸、高沸、共沸等副产物收料，到精制硅油、硅橡胶、功能性硅烷产出，<br />
          批次、收率、能耗、成本一条链看得见。
        </p>
        <ul class="brand-points">
          <li>
            <i class="bp-ico bp-ico-prod" />
            <span><b>生产批次</b><em>配方投料 · 投料偏差 · 收率核算</em></span>
          </li>
          <li>
            <i class="bp-ico bp-ico-wms" />
            <span><b>采购仓储</b><em>收料通知 · 过磅磅差 · 批次追溯</em></span>
          </li>
          <li>
            <i class="bp-ico bp-ico-qa" />
            <span><b>质量化验</b><em>来料 / 中控 / 成品 · COA 报告</em></span>
          </li>
          <li>
            <i class="bp-ico bp-ico-energy" />
            <span><b>能源设备</b><em>吨产品能耗 · 设备状态 · 批次成本</em></span>
          </li>
        </ul>
      </div>
    </div>
  </div>
</template>

<script setup>
  import { captcha } from '@/api/user'
  import { checkDB } from '@/api/initdb'
  import { reactive, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { useRouter } from 'vue-router'
  import { useUserStore } from '@/pinia/modules/user'
  import Logo from '@/components/logo/index.vue'
  import { isDev } from '@/utils/env.js'

  defineOptions({
    name: 'Login'
  })

  const router = useRouter()
  const captchaRequiredLength = ref(6)
  // 验证函数
  const checkUsername = (rule, value, callback) => {
    if (value.length < 5) {
      return callback(new Error('请输入正确的用户名'))
    } else {
      callback()
    }
  }
  const checkPassword = (rule, value, callback) => {
    if (value.length < 6) {
      return callback(new Error('请输入正确的密码'))
    } else {
      callback()
    }
  }
  const checkCaptcha = (rule, value, callback) => {
    if (!loginFormData.openCaptcha) {
      return callback()
    }
    const sanitizedValue = (value || '').replace(/\s+/g, '')
    if (!sanitizedValue) {
      return callback(new Error('请输入验证码'))
    }
    if (!/^\d+$/.test(sanitizedValue)) {
      return callback(new Error('验证码须为数字'))
    }
    if (sanitizedValue.length < captchaRequiredLength.value) {
      return callback(
        new Error(`请输入至少${captchaRequiredLength.value}位数字验证码`)
      )
    }
    if (sanitizedValue !== value) {
      loginFormData.captcha = sanitizedValue
    }
    callback()
  }

  // 获取验证码
  const loginVerify = async () => {
    const ele = await captcha()
    captchaRequiredLength.value = Number(ele.data?.captchaLength) || 0
    picPath.value = ele.data?.picPath
    loginFormData.captchaId = ele.data?.captchaId
    loginFormData.openCaptcha = ele.data?.openCaptcha
  }
  loginVerify()

  // 登录相关操作
  const loginForm = ref(null)
  const picPath = ref('')
  const loginFormData = reactive({
    username: 'admin',
    password: '',
    captcha: '',
    captchaId: '',
    openCaptcha: false
  })
  const rules = reactive({
    username: [{ validator: checkUsername, trigger: 'blur' }],
    password: [{ validator: checkPassword, trigger: 'blur' }],
    captcha: [{ validator: checkCaptcha, trigger: 'blur' }]
  })

  const userStore = useUserStore()
  const login = async () => {
    return await userStore.LoginIn(loginFormData)
  }
  const submitForm = () => {
    loginForm.value.validate(async (v) => {
      if (!v) {
        // 未通过前端静态验证
        ElMessage({
          type: 'error',
          message: '请正确填写登录信息',
          showClose: true
        })
        return false
      }

      // 通过验证，请求登陆
      const flag = await login()

      // 登陆失败，刷新验证码
      if (!flag) {
        await loginVerify()
        return false
      }

      // 登陆成功
      return true
    })
  }

  // 跳转初始化
  const checkInit = async () => {
    const res = await checkDB()
    if (res.code === 0) {
      if (res.data?.needInit) {
        userStore.NeedInit()
        await router.push({ name: 'Init' })
      } else {
        ElMessage({
          type: 'info',
          message: '已配置数据库信息，无法初始化'
        })
      }
    }
  }
</script>

<style scoped>
  .login-page {
    position: relative;
    width: 100%;
    height: 100%;
    overflow: hidden;
    background: #040d14;
  }
  .login-bg {
    position: absolute;
    inset: 0;
    background: url('../../assets/login_chem_bg.svg') center / cover no-repeat;
  }
  /* 左侧压暗保证白卡对比度，右侧保留装置细节 */
  .login-veil {
    position: absolute;
    inset: 0;
    background: linear-gradient(
      100deg,
      rgba(4, 13, 20, 0.95) 0%,
      rgba(4, 13, 20, 0.8) 32%,
      rgba(4, 13, 20, 0.28) 62%,
      rgba(4, 13, 20, 0.55) 100%
    );
  }
  .login-wrap {
    position: relative;
    height: 100%;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: clamp(2rem, 5vw, 6rem);
    padding: 1.5rem 2rem;
  }

  /* ---- 登录卡片 ---- */
  .login-card {
    flex: 0 0 auto;
    width: 400px;
    max-width: 92vw;
    background: #fff;
    border-radius: 18px;
    padding: 2.1rem 2.2rem 1.5rem;
    box-shadow: 0 28px 72px -16px rgba(0, 0, 0, 0.66);
  }
  .login-logo {
    display: flex;
    justify-content: center;
  }
  .login-head {
    text-align: center;
    margin: 0.7rem 0 1.6rem;
  }
  .login-company {
    font-size: 12px;
    letter-spacing: 1.5px;
    color: #94a3b8;
    margin: 0 0 8px;
  }
  .login-title {
    margin: 0;
    font-size: 23px;
    font-weight: 700;
    line-height: 1.35;
    color: #0f172a;
    letter-spacing: 0.5px;
  }
  /* 平台定位另起一行、换色，避免 12 个字挤成一坨 */
  .login-title-sub {
    display: block;
    font-size: 19px;
    font-weight: 600;
    color: #0d7f8f;
    letter-spacing: 2px;
  }
  .login-slogan {
    margin: 10px 0 0;
    font-size: 12.5px;
    color: #94a3b8;
  }
  .captcha-box {
    width: 34%;
    height: 40px;
    border-radius: 6px;
    overflow: hidden;
    background: #eef3fa;
  }
  .login-btn {
    height: 44px;
    width: 100%;
    font-size: 15px;
    letter-spacing: 4px;
  }
  .login-foot {
    text-align: center;
    font-size: 11px;
    color: #cbd5e1;
    padding-top: 4px;
  }

  /* ---- 右侧品牌区 ---- */
  .login-brand {
    flex: 0 1 540px;
    color: #d7e9f0;
  }
  .brand-eyebrow {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 11px;
    letter-spacing: 2.2px;
    color: #6fd6c8;
    margin-bottom: 18px;
  }
  .brand-dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: #2ee8c8;
    box-shadow: 0 0 12px #2ee8c8;
  }
  .brand-title {
    font-size: 34px;
    line-height: 1.35;
    font-weight: 700;
    margin: 0 0 16px;
    color: #f0fbff;
    letter-spacing: 1.5px;
    text-shadow: 0 0 28px rgba(46, 232, 200, 0.3);
  }
  .brand-desc {
    font-size: 13.5px;
    line-height: 1.95;
    color: #8fb3c4;
    margin: 0 0 24px;
  }
  .brand-points {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .brand-points li {
    display: flex;
    align-items: center;
    gap: 10px;
    font-size: 13.5px;
    color: #bcd9e4;
    padding: 9px 0;
    border-bottom: 1px dashed rgba(125, 180, 200, 0.16);
  }
  .brand-points li:last-child {
    border-bottom: none;
  }
  .brand-points b {
    color: #e6f7ff;
    font-weight: 600;
  }
  /* 标签与说明之间留固定间距，替代原来的全角空格 */
  .brand-points em {
    font-style: normal;
    margin-left: 10px;
    color: #9dc0d0;
  }
  .bp-ico {
    width: 6px;
    height: 6px;
    border-radius: 2px;
    flex: 0 0 6px;
  }
  .bp-ico-prod {
    background: #2ee8c8;
    box-shadow: 0 0 10px rgba(46, 232, 200, 0.8);
  }
  .bp-ico-wms {
    background: #7bf1a8;
    box-shadow: 0 0 10px rgba(123, 241, 168, 0.7);
  }
  .bp-ico-qa {
    background: #a78bfa;
    box-shadow: 0 0 10px rgba(167, 139, 250, 0.7);
  }
  .bp-ico-energy {
    background: #ffb74d;
    box-shadow: 0 0 10px rgba(255, 183, 77, 0.7);
  }

  @media (max-width: 1023px) {
    .login-veil {
      background: rgba(4, 13, 20, 0.88);
    }
    .login-card {
      width: 100%;
    }
  }
</style>
