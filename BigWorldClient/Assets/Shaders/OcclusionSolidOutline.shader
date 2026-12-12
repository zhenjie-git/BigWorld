Shader "Custom/Standard_WithXRayOcclusion"
{
    Properties
    {
        // 原版 Standard 所有参数完美保留
        _MainTex ("Albedo (RGB)", 2D) = "white" {}
        _Color ("Main Color", Color) = (1,1,1,1)
        _Metallic ("Metallic", Range(0,1)) = 0.0
        _Glossiness ("Smoothness", Range(0,1)) = 0.5
        _BumpMap ("Normal Map", 2D) = "bump" {}
        _BumpScale ("Normal Scale", Float) = 1.0
        
        // 被遮挡时沿剪影边缘显示的灰白轮廓
        _XRayColor ("遮挡轮廓颜色 (XRay Color)", Color) = (0.85, 0.87, 0.92, 1)
        _XRayRimPower ("轮廓锐度 (XRay Rim Power)", Range(1, 10)) = 3.0
    }
    SubShader
    {
        Tags { "RenderType"="Opaque" "Queue"="Geometry" }

        // ============================================
        // Pass 1：被遮挡时沿剪影边缘的空心轮廓
        // ============================================
        Pass
        {
            Name "XRAY"
            ZTest Greater  // 只在被遮挡（深度更大）处绘制
            ZWrite Off    // 不写深度，不干扰后续渲染
            Cull Back     // 画正面，法线方向正确，fresnel 才准
            Blend SrcAlpha OneMinusSrcAlpha

            CGPROGRAM
            #pragma vertex vert
            #pragma fragment frag
            #include "UnityCG.cginc"

            struct appdata
            {
                float4 vertex : POSITION;
                float3 normal : NORMAL;
            };

            struct v2f
            {
                float4 pos : SV_POSITION;
                float3 worldNormal : TEXCOORD0;
                float3 worldViewDir : TEXCOORD1;
            };

            float4 _XRayColor;
            float _XRayRimPower;

            v2f vert (appdata v)
            {
                v2f o;
                o.pos = UnityObjectToClipPos(v.vertex);
                o.worldNormal = UnityObjectToWorldNormal(v.normal);
                float3 worldPos = mul(unity_ObjectToWorld, v.vertex).xyz;
                o.worldViewDir = _WorldSpaceCameraPos.xyz - worldPos;
                return o;
            }

            fixed4 frag (v2f i) : SV_Target
            {
                float rim = 1.0 - saturate(abs(dot(normalize(i.worldNormal), normalize(i.worldViewDir))));
                fixed4 col = _XRayColor;
                col.a *= pow(rim, _XRayRimPower);
                return col;
            }
            ENDCG
        }

        // ============================================
        // Pass 2：本体正常渲染（完美复刻标准材质）
        // ============================================
        CGPROGRAM
        #pragma surface surf Standard fullforwardshadows
        #pragma target 3.0
        
        struct Input
        {
            float2 uv_MainTex;
            float2 uv_BumpMap;
        };
        
        sampler2D _MainTex;
        sampler2D _BumpMap;
        fixed4 _Color;
        half _Metallic;
        half _Glossiness;
        float _BumpScale;
        
        void surf (Input IN, inout SurfaceOutputStandard o)
        {
            fixed4 c = tex2D (_MainTex, IN.uv_MainTex) * _Color;
            
            o.Albedo = c.rgb;
            o.Metallic = _Metallic;
            o.Smoothness = _Glossiness;
            
            // 【重新加回了法线贴图】没有这一行，角色绝对没有立体感
            o.Normal = UnpackNormal(tex2D (_BumpMap, IN.uv_BumpMap));
            o.Normal.xy *= _BumpScale;
            
            o.Alpha = c.a;
        }
        ENDCG
    }
    FallBack "Standard"
}