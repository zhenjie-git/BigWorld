Shader "BigWorld/Breakwater Armor"
{
    Properties
    {
        _MainTex ("Paint", 2D) = "white" {}
        _MetallicGlossMap ("Metal and smoothness", 2D) = "black" {}
        _EmissionMap ("Signals", 2D) = "black" {}
        [HDR] _EmissionColor ("Signal strength", Color) = (1,1,1,1)
        _Metallic ("Metallic", Range(0, 1)) = 0.52
        _GlossMapScale ("Smoothness", Range(0, 1)) = 0.92
        _Edge ("Edge highlight", Range(0, 1)) = 0.32
        _XRayColor ("Occlusion outline", Color) = (0,0.8,1,1)
        _XRayRimPower ("Outline falloff", Range(1, 10)) = 3
    }
    SubShader
    {
        Tags { "RenderType"="Opaque" "Queue"="Geometry" }
        UsePass "Custom/Standard_WithXRayOcclusion/XRAY"

        CGPROGRAM
        #pragma surface Surface Standard fullforwardshadows addshadow
        #pragma target 3.0
        sampler2D _MainTex;
        sampler2D _MetallicGlossMap;
        sampler2D _EmissionMap;
        half4 _EmissionColor;
        half _Metallic;
        half _GlossMapScale;
        half _Edge;

        struct Input
        {
            float2 uv_MainTex;
            float3 worldPos;
            float3 worldNormal;
        };

        void Surface(Input input, inout SurfaceOutputStandard surface)
        {
            half3 paint = tex2D(_MainTex, input.uv_MainTex).rgb;
            half4 finish = tex2D(_MetallicGlossMap, input.uv_MainTex);
            half3 signals = tex2D(_EmissionMap, input.uv_MainTex).rgb;
            half3 normal = normalize(input.worldNormal);
            half3 view = normalize(UnityWorldSpaceViewDir(input.worldPos));
            half3 reflection = reflect(-view, normal);
            half rim = 1.0h - saturate(dot(normal, view));
            half sky = saturate(normal.y * 0.5h + 0.5h);
            half strip = pow(saturate(1.0h - abs(reflection.y - 0.38h)), 9.0h);
            half3 highlight = half3(0.56h, 0.79h, 1.0h) * _Edge * finish.r * (rim * rim + strip * 0.69h);
            surface.Albedo = paint * 1.18h;
            surface.Metallic = finish.r * _Metallic;
            surface.Smoothness = finish.a * _GlossMapScale;
            surface.Emission = signals * _EmissionColor.rgb + paint * (0.19h + sky * 0.32h) + highlight;
            surface.Alpha = 1.0h;
        }
        ENDCG
    }
}
